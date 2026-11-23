# 03 · Arquitectura: escala, concurrencia, resiliencia, seguridad y performance

## 1. Vista general (procesos)

```
                 ┌──────────────┐
 Proveedores ───►│  ingest      │  verifica firma, guarda receipt, encola, 200 OK  (muy barato)
 (webhooks)      └──────┬───────┘
                        │ River (PostgreSQL)
 Navegador ──HTTPS──►┌──▼───────────┐       ┌──────────────┐
 (SPA React)         │  api         │◄─────►│ PostgreSQL   │  fuente de verdad (+ River jobs)
                     └──┬───────────┘       └──────▲───────┘
                        │                          │
                     ┌──▼───────────┐              │
                     │  worker      │──────────────┘   procesa ingest, outbound, assignment,
                     └──┬───────────┘                  automation, notifications, ai
                        │ publish (Redis pub/sub)
 Navegador ──WSS────►┌──▼───────────┐       ┌──────────────┐
                     │  realtime    │◄─────►│ Redis        │  presencia, typing, fanout, rate limits
                     └──────────────┘       └──────────────┘
                     S3/MinIO: adjuntos (URLs firmadas de corta duración)
```

Un solo binario Go con subcomandos (`omni api`, `omni worker`, `omni realtime`, `omni ingest`, `omni migrate`) o varios `cmd/`. En local todo puede correr en un proceso (`omni all`); en producción cada rol escala por separado. **Esto es el aislamiento de fallos**: si un worker se satura, la API y la ingestión siguen respondiendo.

> **Discrepancia con tus docs:** propongo `ingest` como rol separado desde el diseño (puede vivir dentro de `api` al principio). Los webhooks son el punto donde llegan los picos; si comparten pool con la API, un pico de WhatsApp vuelve lenta la UI de los agentes.

## 2. ¿Qué pasa cuando llegan millones de mensajes?

Hagamos números, porque "millones" asusta menos con cuentas:

| Volumen | Media | Pico (×10) | Lectura |
|---|---|---|---|
| 1 M mensajes/día | ~12 msg/s | ~120 msg/s | Un PostgreSQL modesto lo soporta sobrado. |
| 10 M/día | ~116 msg/s | ~1.200 msg/s | Requiere índices cuidados, pools bien dimensionados, batching de realtime. |
| 100 M/día | ~1.160 msg/s | ~12.000 msg/s | Particionado, réplicas de lectura, posible NATS para fanout, varios primarios por región o por grupo de tenants (*cells*). |

Cada mensaje entrante cuesta aprox.: 1 insert receipt + 1 job + (contact lookup) + 1 update conversación + 1 insert mensaje + 1 insert outbox/job + publicación realtime. ≈ 5–7 escrituras. **El cuello de botella real no suele ser Go**, sino:

1. **Filas calientes**: una conversación muy activa o `agent_load` muy disputado. Mitigación: transacciones cortas, nada de llamadas de red dentro de una transacción, `SKIP LOCKED`.
2. **Tamaño de tablas** (`messages` con miles de millones de filas). Mitigación: UUIDv7, índices mínimos y compuestos (`(conversation_id, seq)`), **particionado por tiempo** (mensual) de `messages` y `webhook_receipts` cuando superen ~100 M filas, purga de receipts procesados tras N días.
3. **Fanout de WebSockets** (1 mensaje → N agentes conectados). Mitigación: canales por tenant/inbox/conversación, el realtime solo envía a quien está suscrito, coalescencia de eventos (agrupar 50 ms).
4. **Límites de los proveedores** (WhatsApp, Meta). Mitigación: rate limiter por conexión (token bucket en Redis) y colas `outbound:<provider>`.

**Estrategia de crecimiento (en este orden, solo al medir):** índices/consultas → pools y tamaños de instancia → particionado → réplicas de lectura para reportes/búsqueda → mover analytics a un read model (o ClickHouse) → NATS JetStream para eventos → *cells* (grupos de tenants en clústeres independientes; también resuelve residencia de datos para enterprise).

## 3. Concurrencia y eficiencia en Go

Go es excelente aquí, pero "multihilo" sin límites es como se caen los sistemas. Reglas:

- **Concurrencia acotada siempre**: cada cola de River tiene `MaxWorkers` fijo. Nunca `go func()` por cada item sin semáforo (`errgroup.SetLimit`).
- **`context.Context` en todo**, con timeout: HTTP entrante (p. ej. 10 s), consulta SQL (2–5 s), llamada a proveedor (10–30 s). Sin timeout = goroutines colgadas = memoria que crece.
- **Pools dimensionados**: `pgxpool` con `MaxConns` calculado (suma de todos los procesos < `max_connections` de PostgreSQL; usa PgBouncer en modo transacción si hay muchas réplicas; ojo: con PgBouncer usar `SET LOCAL` y no prepared statements de sesión).
- **`GOMEMLIMIT`** configurado al ~80 % de la memoria del contenedor y `GOMAXPROCS` acorde a la CPU asignada (Go 1.25+ ya lo respeta en contenedores; verifica tu versión).
- **Backpressure**: si la cola `ingest` supera un umbral, la ingestión sigue aceptando (es barata) pero los consumidores priorizan; para la API pública, `429` con `Retry-After` por tenant.
- **Equidad entre tenants** (un tenant con campaña masiva no debe frenar a otros): cuotas por tenant en ingestión; si excede, sus jobs van a la cola `bulk` con menor prioridad.
- **WebSockets**: una goroutine de lectura y una de escritura por conexión, buffer de envío acotado (p. ej. 256 eventos); si se llena, se desconecta al cliente lento (se reconecta y resincroniza vía API). 10 k conexiones ≈ 20 k goroutines ≈ decenas de MB: barato.
- **Perfilado**: `net/http/pprof` en un puerto interno; perfiles continuos (Pyroscope/Grafana) en Fase 8.
- **Evitar asignaciones innecesarias** solo cuando el profiler lo diga; antes, claridad.

## 4. Colas, outbox y backpressure

> **Discrepancia/concreción respecto a tus docs:** tus docs dicen "evaluar River o un outbox propio". Recomiendo **decidir River ya (ADR-016)**.

Por qué River:
- Los jobs viven en PostgreSQL → **encolar en la misma transacción** que el cambio de negocio (`client.InsertTx(ctx, tx, args)`). Eso *es* el patrón outbox, sin escribir un publicador propio.
- Reintentos con backoff, jobs únicos, programados (para snooze/SLA), colas con concurrencia propia, UI web opcional.
- Una dependencia menos crítica (Redis puede caerse sin perder trabajo).

Esquema de colas inicial:

| Cola | Ejemplos | Concurrencia orientativa |
|---|---|---|
| `ingest` | procesar webhook → mensaje | alta |
| `outbound_<provider>` | enviar mensaje a WhatsApp/email | limitada por rate limit del proveedor |
| `assignment` | asignar, drenar cola de espera | media |
| `automation` | evaluar reglas | media |
| `realtime_fanout` | (si no se publica directo) | alta |
| `notifications` | email/push a agentes | baja |
| `scheduled` | snooze, SLA, reconciliación | baja |
| `bulk` | importaciones, campañas, tenant ruidoso | baja |
| `ai` | embeddings, resúmenes | baja, aislada |

**Eventos de integración** (para webhooks a clientes, futuros consumidores externos): tabla `outbox_events` con esquema versionado + un job que los entrega. Consumidores internos idempotentes con `processed_events (consumer, event_id)`.

**DLQ y replay**: los jobs que agotan reintentos quedan `discarded`; pantalla de admin para verlos, entender el error (categoría, no datos sensibles) y reintentar.

Cuándo añadir NATS JetStream: cuando necesites fanout a muchos consumidores independientes, streaming entre regiones o más de ~5–10 k eventos/s sostenidos. No antes.

## 5. Resiliencia: "que no se caiga por problemas de código"

| Riesgo | Medida |
|---|---|
| Panic en un handler o job | Middleware `recover` en HTTP y en cada job (River ya lo hace) → error a Sentry, el proceso sigue vivo. |
| Un bug en un módulo tumba todo | Roles separados (ingest/api/worker/realtime) + colas separadas = *bulkheads*. |
| Proveedor caído | Circuit breaker por proveedor/conexión + backoff con jitter; los mensajes quedan `queued` y la UI lo muestra. |
| Redis caído | Degradación: sin presencia/typing, realtime con *polling* de respaldo; los mensajes siguen entrando (River está en PostgreSQL). |
| PostgreSQL caído | La ingestión devuelve 503 y el proveedor reintenta (no perdemos nada porque no hicimos ack). Alta disponibilidad gestionada + backups con PITR. |
| Despliegues | Graceful shutdown (dejar de aceptar, terminar jobs en curso, cerrar WS con código de reconexión), migraciones *expand/contract* compatibles hacia atrás. |
| Memoria/CPU | Límites de contenedor + `GOMEMLIMIT`; autoescalado por cola (worker) y por CPU/conexiones (api/realtime). |
| Errores silenciosos | SLOs con alertas: p. ej. "99,9 % de mensajes entrantes visibles para el agente en < 2 s", "0 mensajes en DLQ sin revisar > 1 h". |
| Datos corruptos por bug | Constraints en BD (FK compuestas con `tenant_id`, CHECKs de estado), jobs de reconciliación, auditoría. |

**Pruebas de caos ligeras** desde la Fase 2 con el *canal simulador* (ver [06](06_ROADMAP_FASES.md)): duplicados, desorden, timeouts, worker matado a mitad.

## 6. Seguridad backend

- **Autenticación**: sesiones de servidor con cookie `HttpOnly; Secure; SameSite=Lax`, rotación de id de sesión al iniciar sesión, revocación. Contraseñas Argon2id. MFA TOTP (Fase 5) y SSO OIDC/SAML (Fase 6 enterprise). **No JWT en localStorage.**
- **CSRF**: token sincronizado o patrón double-submit para métodos no seguros (además de SameSite).
- **API tokens**: con prefijo identificable (`omni_live_…`), guardados como hash, con *scopes* y caducidad.
- **Autorización**: RBAC + chequeos por recurso en la capa de aplicación (no en handlers). Cada caso de uso recibe un `Actor` con tenant, rol y permisos. Tests adversariales por endpoint (tu lista de MULTITENANCY_SECURITY §9 es muy buena: conviértela en suite).
- **Aislamiento de tenant en BD**: `tenant_id` en todas las tablas, FK compuestas `(tenant_id, id)`, **RLS** con `SET LOCAL app.tenant_id = …` en cada transacción (helper `tx.WithTenant(ctx, fn)`), rol de BD de la app sin `BYPASSRLS`.
- **Secretos de proveedores**: cifrado de sobre (*envelope encryption*) con KMS; descifrado solo dentro del adaptador.
- **Webhooks**: firma HMAC + timestamp + ventana anti-replay, límite de tamaño, rate limit por conexión.
- **SSRF**: descargas de media solo vía cliente HTTP con lista de bloqueo de IPs privadas/metadata y resolución DNS controlada.
- **Adjuntos**: validar tipo real (magic bytes), tamaño, antivirus (ClamAV) en cola, URLs firmadas de 5–15 min.
- **Auditoría**: módulo `audit` append-only para acciones sensibles (login, permisos, exportaciones, borrados, cambios de reglas).
- **Supply chain**: `govulncheck`, `pnpm audit`/Dependabot, escaneo de secretos (gitleaks) en CI y como hook.
- **Rate limiting**: por IP en login, por tenant/token en API.

## 7. Seguridad frontend

- **CSP estricta** (`script-src 'self'`, sin `unsafe-inline`), `X-Frame-Options`/`frame-ancestors`, `Referrer-Policy`, HSTS.
- **Contenido de clientes es hostil**: nunca `dangerouslySetInnerHTML` sin sanitizar. Los **emails HTML se renderizan en un `<iframe sandbox>`** sin scripts, tras DOMPurify en el backend o frontend, con imágenes remotas bloqueadas por defecto (privacidad, tracking pixels).
- Enlaces externos con `rel="noopener noreferrer"`.
- Nada de tokens en `localStorage`; la cookie de sesión no es accesible a JS.
- **Widget de chat web**: app separada, origen distinto, `postMessage` con validación estricta de origen, verificación de identidad de usuarios logueados por HMAC (el sitio del cliente firma el `user_id`).
- Las guardas de ruta son UX; el backend decide.
- Source maps solo a Sentry, no públicos.

## 8. Performance y UX

**Frontend**
- Lista de conversaciones y timeline **virtualizados** (TanStack Virtual) desde el inicio en esas dos vistas: es seguro que se necesitará. Paginación por cursor (`before_seq`).
- Optimistic updates al enviar (con `client_message_id`), reconciliados por WebSocket.
- Eventos WS → `queryClient.setQueryData` (parche) en vez de invalidar todo.
- *Code splitting* por ruta; presupuesto de bundle en CI (p. ej. < 250 KB gzip para la carga inicial de la bandeja).
- Atajos de teclado y **paleta de comandos** (Ctrl/Cmd+K): el agente debe poder trabajar sin ratón (siguiente conversación, asignarme, resolver, macro, etiqueta).
- Accesibilidad: componentes Radix (vía shadcn) + tests axe en Playwright.
- Estados explícitos de red: "enviando", "enviado", "fallido – reintentar", "desconectado – reconectando".

**Backend**
- Objetivos iniciales (SLO): API p95 < 200 ms en lecturas de bandeja; mensaje entrante visible en < 2 s p99; envío aceptado en < 300 ms (el envío real es asíncrono).
- `EXPLAIN ANALYZE` revisado para cada consulta nueva de listas (skill del kit). Lista de bandeja con índice `(tenant_id, inbox_id, status, last_activity_at DESC)`.
- Contadores de la barra lateral ("Mis abiertas: 12") desde tabla de contadores o caché con TTL corto, no `COUNT(*)` en cada carga.

## 9. Nuevas ADR que recomiendo

| ADR | Decisión propuesta |
|---|---|
| ADR-016 | River como sistema de jobs y mecanismo de outbox interno |
| ADR-017 | Contract-first OpenAPI: `oapi-codegen` (strict server) + Orval (cliente + mocks MSW) |
| ADR-018 | UUIDv7 para identificadores |
| ADR-019 | Roles de proceso: `api`, `ingest`, `worker`, `realtime` (mismo binario) |
| ADR-020 | Sesiones con cookie HttpOnly + CSRF; sin JWT en el navegador |
| ADR-021 | Secuencia por conversación (`last_seq`) como orden canónico |
| ADR-022 | Concurrencia optimista (`version` + `ETag/If-Match`) para edición de agregados |
| ADR-023 | Frontend por features con API pública y límites verificados por lint |
| ADR-024 | Monorepo: Go en la raíz, `web/` como workspace pnpm |
| ADR-025 | Canal simulador como proveedor de primera clase para tests y demos |

## 10. Otras discrepancias con tus docs

1. **Layout del repo**: tus docs proponen `apps/api` + `backend/` + `frontend/` a la vez, lo que duplica raíces. Propongo la estructura de [04](04_ESTRUCTURA_REPO_MODULAR.md) (estándar Go: `cmd/` + `internal/`).
2. **Orden del roadmap**: tu Fase 3 ("Reliable messaging") va después del núcleo; la adelanto y la fusiono con el núcleo. Construir primero sin idempotencia y añadirla después obliga a reescribir.
3. **Pruebas de carga**: no solo en "Scale and hardening"; un test k6 pequeño en CI nocturno desde la Fase 2.
4. **Virtualización**: tus docs dicen "cuando se mida"; para timeline y lista de conversaciones la adoptaría desde el día 1 (es casi seguro y retrofit duele por el scroll anchoring).
5. **Observabilidad**: el stack completo (Prometheus+Grafana+Loki+Tempo+Sentry) es mucho para empezar en local. Fase 1: slog + OpenTelemetry exportando a un único contenedor `grafana/otel-lgtm` (todo en uno) + Sentry. Mismo código, menos piezas.

## 11. Despliegue dual: SaaS y self-hosted (ADR-0026)

| Aspecto | SaaS (lo operas tú) | Self-hosted (servidor de la empresa) |
|---|---|---|
| Artefacto | Misma imagen `omni` | Misma imagen `omni` |
| Topología | Roles separados y autoescalado | `omni all` en 1 servidor para instalaciones pequeñas; roles separados para grandes |
| Dependencias | PostgreSQL + Valkey + S3 gestionados | Los mismos, en contenedores o los que ya tenga la empresa |
| Tenants | Muchos | Uno o pocos (mismo modelo de datos) |
| Auth | Local + SSO por tenant | Normalmente SSO corporativo (Entra ID/AD, Keycloak) |
| Billing/cuotas | Activado | Desactivado (feature flag) |
| Telemetría al proveedor | Interna | Desactivada por defecto |
| Actualizaciones | Despliegue continuo | Versiones semánticas + notas de migración + `omni migrate up` |
| Instalación | — | Compose de producción (F4), Helm chart (F5) |

Reglas que derivan de esto: nada de servicios cloud propietarios obligatorios, configuración 100 % por variables de entorno validadas al arrancar, y un job de CI que instala desde cero con el compose de producción.

Para el hosting del SaaS al principio basta un PaaS con contenedores y PostgreSQL gestionado (o un VPS con Docker Compose y backups). Se decide en la Fase 4, cuando haya algo que desplegar.
