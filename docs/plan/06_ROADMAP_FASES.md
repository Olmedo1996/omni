# 06 · Roadmap por fases

> Estimaciones orientativas para **una persona a ~15–20 h/semana con Claude Code**. Ajusta cuando respondas la pregunta E1. Cada fase tiene un **criterio de salida** verificable: no se pasa a la siguiente sin cumplirlo.

Diferencia principal con tu `ROADMAP.md`: la mensajería fiable (tu Fase 3) se construye **junto** al núcleo, usando un **canal simulador** antes de cualquier proveedor real, y las pruebas de carga empiezan pronto.

```
F0 Preparación ─► F1 Fundación ─► F2 Núcleo fiable ─► F3 Canales reales ─► F4 Operación avanzada ─► MVP comercial
  (2–4 sem)        (3–4 sem)       (6–8 sem)            (4–6 sem)             (6–8 sem)
                                                                         ─► F5 SaaS/Enterprise ─► F6 IA ─► F7 Escala
```

---

## Fase 0 · Preparación (2 a 4 semanas)

**Aquí no se escribe código de producto.** Es la fase que te faltaba: convertir ideas en decisiones.

| # | Tarea | Herramienta | Resultado |
|---|---|---|---|
| 0.1 | Responder preguntas ⭐ de [01 §3](01_CONSOLIDACION_Y_PREGUNTAS.md#3-preguntas-abiertas-y-decisiones-pendientes) | Tú | Decisiones escritas en `docs/plan/01` |
| 0.2 | Instalar entorno con `scripts/setup/*` y `make doctor`; subir el repo a GitHub | [05 §1–2](05_GUIA_CLAUDE_CODE.md) | Repo en GitHub, Claude Code configurado |
| 0.3 | Inventario funcional de Chatwoot por módulo | subagente `researcher` | `docs/research/chatwoot-features.md` (qué hace, priorizado MVP / después / nunca) |
| 0.4 | Recopilar quejas de usuarios de Chatwoot (issues) sobre duplicados, asignación, reglas, rendimiento | `researcher` | `docs/research/chatwoot-issues.md` con enlaces |
| 0.5 | Inventario de UX de referencia: layout, navegación, atajos, paleta de comandos, vistas, macros | `researcher` + capturas tuyas | notas privadas en `docs/research/private/` → principios propios en `docs/design/UX_PRINCIPLES.md` |
| 0.6 | Glosario y user journeys (agente, supervisor, admin, cliente final) | Claude + tú | `docs/GLOSSARY.md`, `docs/JOURNEYS.md` |
| 0.7 | Pasar ADR-001…015 a archivos en `docs/adr/` y aceptarlas; crear ADR-016…025 de [03 §9](03_ARQUITECTURA_ESCALA_SEGURIDAD.md#9-nuevas-adr-que-recomiendo) | `/adr` | ADRs `Accepted` |
| 0.8 | Spec del MVP (alcance cerrado) | `/spec` | `specs/0000-mvp-scope/spec.md` |
| 0.9 | Wireframes de bandeja, conversación, ajustes de inbox y widget | Figma/Excalidraw o pídeme un diseño | Imágenes en `docs/design/` |
| 0.10 | Design tokens y lista de componentes base de `packages/ui` | Claude + tú | `docs/design/tokens.md` |
| 0.11 | Modelo de amenazas ligero (STRIDE por flujo: webhook, login, envío, adjuntos) | `architect` | `docs/THREAT_MODEL.md` |
| 0.12 | **Walking skeleton**: `cmd/omni` con `api` + `/healthz`, una migración, un endpoint `GET /me` desde OpenAPI generado, una pantalla React que lo llama con el cliente Orval, Docker Compose, CI verde | plan mode + `go-backend` + `frontend` | Primer PR fusionado |

**Criterio de salida F0:** ADRs aceptadas · spec del MVP aprobada · wireframes · walking skeleton con CI verde (gen + lint + test + drift).

> Si Go es nuevo para ti: durante 0.2–0.4 haz un mini-proyecto de práctica (API de "notas" con Chi, pgx, sqlc, goose, Testcontainers) con Claude en output style *Learning*. Una semana aquí ahorra un mes después.

---

## Fase 1 · Fundación de plataforma (3 a 4 semanas)

- `internal/platform`: config, `db` + `tx.WithTenant` (con `SET LOCAL` y RLS), `id` (UUIDv7), `clock`, `httpx` (errores problem+json, request id, recover), `observability` (slog + OTel → `otel-lgtm`), `jobs` (River), `auth` (sesiones), `ratelimit`.
- Módulos `identity` (registro, login, logout, sesiones, Argon2id) y `tenancy` (tenants, memberships, roles, invitaciones).
- Frontend: shell de la app (layout de 3 columnas vacío, según `docs/design/UX_PRINCIPLES.md`), login, selector de tenant, `packages/ui` con componentes base, i18n, tema claro/oscuro.
- Reglas de límites: depguard + reglas de límites de Biome (ADR-0035) activos en CI.
- Suite de **aislamiento de tenant** (tu lista de MULTITENANCY_SECURITY §9 como tests).

**Salida F1:** dos tenants operan en paralelo y los tests demuestran que ninguno ve datos del otro (API, BD con RLS, caché).

---

## Fase 2 · Núcleo de atención con mensajería fiable (6 a 8 semanas)

Orden recomendado de specs:
1. `contacts` + `contact_identities`.
2. `inboxes` + `channel_connections` + **canal `simulator`** (adaptador de pruebas que emite webhooks reales firmados y puede inyectar: duplicados, desorden, retrasos, timeouts, errores 5xx).
3. **Ingestión**: `webhook_receipts` + River + procesamiento idempotente (ver [02 §1–2](02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md)).
4. `conversations`: ciclo de vida, máquina de estados, find-or-create sin carreras, `last_seq`, `version`.
5. `messaging`: mensajes entrantes/salientes, estados de entrega monótonos, `client_message_id`, adjuntos en MinIO.
6. `realtime`: gateway WebSocket, suscripciones autorizadas por tenant/inbox, presencia y "está escribiendo" en Redis.
7. Asignación **manual** + "Claim" con concurrencia optimista + aviso de colisión.
8. Frontend: bandeja (lista virtualizada, filtros en URL), vista de conversación (timeline virtualizado, composer con optimistic update), panel de contacto, paleta de comandos y atajos básicos.
9. Primer **test de carga k6** (p. ej. 200 msg/s con el simulador durante 10 min) en CI nocturno.

**Salida F2:** con el simulador, un agente recibe, ve, toma, responde y resuelve conversaciones. Tests demuestran: webhook ×10 = 1 mensaje; reintentos de worker sin efectos duplicados; dos agentes no pueden tomar la misma conversación; orden correcto con eventos desordenados; worker reiniciado no pierde eventos aceptados.

---

## Fase 3 · Primeros canales reales (4 a 6 semanas)

1. **WhatsApp Cloud API**: verificación de webhook, plantillas, ventana de 24 h, media, estados; matriz de capacidades documentada con la doc oficial vigente (orden revisado en ADR-0028, 05/12/2026).
2. **Telegram Bot API** (webhook con `secret_token`).
3. **Widget web** (`web/apps/widget`): ligero, origen propio, verificación de identidad HMAC, reconexión, adjuntos.
4. **Email** (IMAP/SMTP o proveedor con webhooks), threading por `Message-ID/References`, render en iframe sandbox.
5. Módulo `integrations`: cifrado de credenciales, salud de conexión, caducidad de tokens.
6. Pantalla de **diagnóstico de webhooks** + replay de fallidos.

**Hito beta privada (H3):** WhatsApp + Telegram + login OIDC (Google/Keycloak) + diagnóstico de webhooks ([spec 0000](../../specs/0000-mvp-scope/spec.md)).

**Salida F3:** cada canal tiene matriz de capacidades, tests de contrato con fixtures saneados, runbook operativo, y funciona de extremo a extremo en un entorno de staging.

---

## Fase 4 · Operación avanzada → **MVP comercial** (6 a 8 semanas)

- Asignación automática: round-robin, least-loaded, capacidad, cola de espera, drenado al conectarse, explicación de decisiones ([02 §4](02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#4-enrutamiento-y-asignación-automática)).
- Equipos, disponibilidad, horarios laborales.
- Etiquetas, atributos personalizados, prioridad, snooze.
- Macros y respuestas predefinidas (canned responses).
- **Automatizaciones** con antibucles, idempotencia, dry-run y log visible ([02 §5](02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#5-reglas-automáticas-automation)).
- SLA básico (primera respuesta, resolución) con jobs programados.
- Notificaciones (in-app, email, push web).
- Búsqueda full-text en PostgreSQL.
- Reportes básicos (volumen, tiempos de respuesta, por agente/equipo).
- MFA TOTP (ADR-0031). El SSO OIDC por tenant se adelanta a F3 (spec 0020).
- Despliegue de producción inicial del SaaS y **Docker Compose de producción para self-hosted** (ADR-0026), backups con PITR, alertas sobre SLOs.

**Salida F4 = MVP comercial:** un equipo de soporte puede operar a diario con WhatsApp + Telegram + widget + email, asignación automática y reglas, con SLOs medidos. No hay piloto real: el MVP es un producto ofrecible para equipos de 3 a 10 agentes; backlog en [spec 0000](../../specs/0000-mvp-scope/spec.md).

---

## Fase 5 · SaaS y enterprise
Planes, cuotas, billing (Stripe), auditoría completa visible para el admin del tenant, **SAML**, LDAP/Active Directory on-premise, SCIM, Helm chart para self-hosted, exportación/borrado por contacto y por tenant, API pública + webhooks salientes firmados, más canales (Instagram, Messenger, SMS, LINE).

## Fase 6 · IA
Tal como está en tu `AI_STRATEGY.md`: proveedor abstraído, knowledge base con pgvector, sugerencias de respuesta y resúmenes con humano en el bucle, evaluación antes de automatizar.

## Fase 7 · Escala y hardening
Pruebas de carga y soak a 2× el objetivo de P5, particionado de `messages`, réplicas de lectura, autoescalado por cola, ensayo de restore, pentest externo, evaluación de *cells* y residencia de datos.

---

## Qué preparar antes de escribir la primera línea de código (checklist)

- [x] Respuestas a P1, P3, T1 (23/11/2026)
- [ ] Confirmar licencia (ADR-0027), ADR-0029, ADR-0030 y el resto de ADR Proposed
- [ ] Nombre del producto y repo creado en GitHub (privado)
- [ ] Herramientas instaladas y versiones fijadas en `mise.toml`
- [ ] `make doctor` en verde; `/agents`, `/hooks`, `/mcp` comprobados en Claude Code
- [ ] Inventarios de Chatwoot (features + issues) y principios de UX propios
- [ ] Glosario + journeys
- [ ] ADRs aceptadas (001–025)
- [x] Spec de alcance del MVP aprobada ([0000](../../specs/0000-mvp-scope/spec.md), 05/12/2026)
- [ ] Wireframes de las pantallas núcleo y tokens de diseño
- [ ] Modelo de amenazas ligero
- [x] Plantillas de spec, ADR y PR en el repo
