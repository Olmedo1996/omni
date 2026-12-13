# 0010 · Ingesta fiable de webhooks

**Estado:** Implemented (2026-12-13; decisiones de Claude por encargo de Diego: «spec e implementación a la vez, acepto tus recomendaciones») · **Módulo dueño:** channels (`internal/modules/channels`) · **Fecha:** 2026-12-13

> Backlog: [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs), Fase 2. Depende de 0007 (contactos), 0008 (conexiones) y 0009 (simulador). Cubre Wh4 (base), M14, M15. Referencias: [MESSAGING_AND_CHANNELS](../../docs/MESSAGING_AND_CHANNELS.md), ADR-0007, ADR-0008, ADR-0016.

## 1. Problema
Chatwoot deduplica webhooks con `SET NX` y TTL en Redis: si Redis cae o el TTL pasa, un reintento del proveedor duplica el mensaje; el trabajo se hace dentro de la petición del proveedor. omni guarda un **recibo durable** por evento con clave única en PostgreSQL y procesa aparte con River.

## 2. Objetivos / No objetivos
**Objetivos**
- `POST /webhooks/{provider}/{token}` público (sin sesión ni CSRF): token opaco de la conexión (0008) + firma del proveedor.
- Un recibo (`webhook_receipts`) por `(tenant, conexión, id de evento)`: único, `ON CONFLICT DO NOTHING`; el recibo y su job se crean **en la misma transacción**; se responde 200 sin hacer el trabajo.
- Job `channels.process_receipt` idempotente: resuelve el contacto (`ResolveByIdentity`), descarta mensajes de contactos bloqueados y ecos propios, y entrega el resto a un `Sink` (puerto que implementa la 0011).
- Límite de tasa por conexión (429 + `Retry-After`).
- Puerto `Adapter` por proveedor (verificar + parsear); el simulador lo implementa.

**No objetivos**
- Crear conversaciones y mensajes (0011/0012): el `Sink` queda sin implementar; el recibo termina `processed/accepted`.
- Estados de entrega monótonos y emparejar ecos con envíos propios (0012). Hoy el eco se descarta como `own_echo`.
- Pantalla de diagnóstico y replay (0017) y purga de recibos antiguos (0017).

## 3. Actores
Proveedor (o simulador) → webhook. Sin permisos de usuario; autenticación por token + firma.

## 4. Flujo
1. Resolver el token (`integrations.ResolveWebhookSecrets`): malformado, desconocido, de otra empresa o de conexión desconectada → **404 idéntico**. El proveedor de la URL debe ser el de la conexión.
2. Límite por conexión (`channels.webhook`, 3000/min). Excedido → 429 sin tocar la BD.
3. `Adapter.Receive`: firma/marca de tiempo → 401; cuerpo inválido → 400; cuerpo > 1 MiB → 413.
4. Una transacción de la empresa: por evento `INSERT … ON CONFLICT DO NOTHING`; si es nuevo, `InsertTx` del job. Respuesta `200 {"events":n,"duplicates":m}`. Fallo de BD/cola → 503 (el proveedor reintenta).
5. Worker: `LOCK` del recibo (`FOR UPDATE`); si no está `pending`, no hace nada; decide (`accepted` | `contact_blocked` | `own_echo` | `unsupported_kind`) y lo cierra en la misma transacción que el efecto.
6. Si el job agota 10 intentos, el recibo pasa a `failed/retries_exhausted` (visible, no queda `pending` para siempre).

## 5. Reglas e invariantes
- Un evento del proveedor = como mucho un recibo y un job, por muchas veces que llegue y por cuantos procesos lo reciban (índice único en PostgreSQL).
- La transacción de recepción no hace llamadas de red (verificar la firma es HMAC local).
- El recibo guarda el evento **normalizado** (texto del mensaje incluido: dato personal), nunca el cuerpo crudo, la firma ni credenciales. Los logs no llevan contenido, firma ni payload.
- El tenant sale del token (que lo lleva dentro) y se confirma contra la fila de la conexión bajo RLS; nunca del cuerpo.
- Un job cuya empresa (metadatos) no coincide con la de sus argumentos se cancela; un recibo de otra empresa no existe para el job (RLS) y no hace nada.

## 6. Concurrencia e idempotencia
- Mismo webhook ×10 en paralelo → 1 recibo, 1 job, 1 contacto (`TestIngestion_SimulatorEndToEnd`).
- Dos workers sobre el mismo recibo → se turnan por `FOR UPDATE`; el segundo ve `processed`.
- Reintentos de River tras un fallo parcial: la transacción entera se deshace (recibo sigue `pending`).
- El 200 en duplicados es deliberado: el proveedor no debe reintentar.

## 7. Contratos
Sin OpenAPI (el cuerpo es del proveedor). Única ruta escrita a mano: se declara en `TestServedRoutesAreTheContract`. Job `channels.process_receipt` (`TenantJob` en la suite de aislamiento). Política de tasa `channels.webhook`. Nueva función de `integrations`: `ResolveWebhookSecrets`.

## 8. Datos
Tabla `webhook_receipts` (migración `20261213100000`): `id, tenant_id, connection_id, provider_event_id, kind, event jsonb, status, outcome, received_at, processed_at`; único `(tenant_id, connection_id, provider_event_id)`; FK compuesta a `channel_connections`; RLS forzada; `CHECK` de coherencia pendiente/cerrado.

| Chatwoot | omni |
|---|---|
| `SET NX` en Redis con TTL | índice único en PostgreSQL, sin TTL |
| trabajo en la petición | recibo + job; 200 inmediato |
| sin registro de lo recibido | recibo duradero con resultado |

## 9. UX
Ninguna (diagnóstico en 0017).

## 10. Observabilidad
Logs sin datos: `webhook rejected` (bad signature / malformed) con `tenant_id`, `connection_id`, `provider`; `receipt processed` (debug) con `kind` y `outcome`. Trazas por OTel de River (traceparent viaja en el job).

## 11. Tests
Unitarios con fakes (`channels/app`), simulador, e2e a través del router real con PostgreSQL y worker, aislamiento de job (`TestTenantJobs`), tabla con RLS y `Seed` (suite 0005).

## 12. Criterios de aceptación
- [x] Mismo webhook ×10 en paralelo = 1 recibo, 1 job, 1 contacto.
- [x] Firma mala o marca antigua → 401 y nada guardado; cuerpo firmado pero inválido → 400.
- [x] Token desconocido, de otra empresa, proveedor distinto → 404 sin distinguir.
- [x] Contacto bloqueado → recibo `discarded/contact_blocked`.
- [x] Eco propio → `discarded/own_echo`.
- [x] Job de otra empresa o sin empresa → cancelado; objeto de otra empresa → sin efecto.
- [x] Límite por conexión → 429 con `Retry-After` (unitario; con Valkey real en CI).

## 13. Rollout
Detrás de los proveedores registrados (`SIMULATOR_ENABLED`). Sin flag propio.

## 14. Clarificaciones (recomendaciones de Claude aceptadas por Diego)
- ¿Un recibo por evento o por webhook? → **Por evento** (un webhook puede traer varios): la unicidad es por evento.
- ¿Guardar el cuerpo crudo? → **No**: solo el evento normalizado; el replay (0017) usará el evento.
- ¿Límite por IP en webhooks? → **No** (un proveedor envía mucho desde pocas IP); sí por conexión. Riesgo: sondeo de tokens con formato válido → una lectura de BD por intento; se acota en 0017.
- ¿Qué hace el job con mensajes aceptados sin 0011? → termina `processed/accepted`; la 0011 enchufa el `Sink`.

## 15. Preguntas abiertas
Retención de recibos (0017). Si los estados `status` deben llegar al `Sink` antes de existir el mensaje (0012).

## 15. Endurecimiento (addendum, 2026-12-13)
Cubre dos riesgos que dejó la implementación inicial:
- **Sondeo de tokens:** la ruta pública de webhooks no tenía límite por IP, y cada token con formato válido cuesta una lectura en BD. Se añade un límite por IP **solo en esa ruta** (`RATE_LIMIT_WEBHOOK_IP_PER_MINUTE`, por defecto 6000, `0` lo desactiva). Es holgado a propósito: un proveedor envía mucho desde pocas direcciones; el límite por conexión (3000/min) sigue siendo el que acota a cada cuenta. Los 429 hacen que el proveedor reintente, no que pierda eventos.
- **Retención de recibos:** el recibo guarda el texto normalizado del evento (dato personal). Un job diario (`channels.purge_receipts`, global, por empresa y por lotes de 1000) borra los recibos terminados (`processed`, `discarded`, `failed`) con más de **30 días**; los `pending` nunca se tocan. 30 días cubre de sobra la ventana de reenvío de cualquier proveedor. Test: `TestReceiptRetention_PurgesOnlyOldFinishedReceipts`.
