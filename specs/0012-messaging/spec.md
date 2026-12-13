# 0012 · Mensajería: entrantes, salientes y notas internas

**Estado:** Implemented (2026-12-13; decisiones de Claude por encargo de Diego) · **Módulo dueño:** conversations (`internal/modules/conversations`) · **Fecha:** 2026-12-13

> Backlog: [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs), Fase 2. Depende de 0011. Referencias: ADR-0021 (`seq`), ADR-0022, ADR-0025 (simulador), [MESSAGING_AND_CHANNELS](../../docs/MESSAGING_AND_CHANNELS.md).

## 1. Problema
Chatwoot guarda el mensaje saliente y lo envía desde un job sin clave de idempotencia (un reintento del cliente duplica el mensaje) y deja que un estado de entrega tardío («sent») pise a uno posterior («read»). omni usa índices únicos, un orden de entrega monótono y la posición `seq` bajo el bloqueo de la conversación.

## 2. Objetivos / No objetivos
**Objetivos**
- Tabla `messages` (entrante/saliente, `message`/`note`, `seq` único por conversación, `client_message_id`, `provider_message_id`, `delivery_status`).
- Entrante: el `Sink` de la ingesta guarda el mensaje (tras encontrar/reabrir/crear la conversación, spec 0011) **una sola vez por `provider_message_id`** aunque lleguen dos eventos distintos con el mismo mensaje.
- Saliente: `POST /conversations/{id}/messages` guarda el mensaje y encola `conversations.deliver_message` con `InsertTx` en la **misma transacción**; idempotente por `client_message_id` (201 la primera vez, 200 el reintento).
- Nota interna: se guarda con `delivery_status = none` y no se encola.
- Entrega: el job lee en una transacción, **llama al proveedor fuera de toda transacción**, y guarda el resultado en otra. Fallo permanente → `failed`; otros → reintento de River; tras 8 intentos → `failed/retries_exhausted`.
- Estados de entrega monótonos: `sent < delivered < read`; `failed` solo antes de cualquier confirmación. Un estado tardío o repetido, o de un mensaje desconocido, no cambia nada.
- `GET /conversations/{id}/messages` (keyset por `seq`, más nuevos primero, `before_seq`, `has_more`).

**No objetivos**
- Adjuntos y URL prefirmada, tipos estructurados, responder a un mensaje, ventana de 24 h, plantillas (specs de canales 0017+ y 0023); edición/borrado de mensajes; tiempo real (0013); política `assignee_only` (0014); retención/purga de mensajes (pendiente de ADR de retención).
- Envío real: el simulador acepta todo (`sim_<id>`); cualquier otro proveedor es fallo permanente hasta que su spec lo implemente.

## 3. Permisos y visibilidad
`conversations.read` / `conversations.write` (0011). Se aplica la visibilidad por inbox de la conversación: otra empresa o un inbox no visible es `404`.

## 4. Decisiones
- **Los mensajes viven en el módulo `conversations`** (no en uno nuevo): `seq` se reparte bajo el `FOR UPDATE` de la fila de la conversación y el mensaje debe confirmarse en la misma transacción; separar módulos obligaba a exponer esa fila. Si crece, se extrae con ADR.
- `seq` sin huecos: se consulta por `client_message_id`/`provider_message_id` **antes** de repartir `seq`, con el bloqueo ya tomado; los índices únicos son la red de seguridad.
- «Gana el mensaje» (0011) sigue valiendo: el entrante sube `version` (vía `Touch`); el saliente y las notas no, para no invalidar el «resolver» del agente que escribe.
- `kind=note` en conversación resuelta se permite (anotar después de cerrar); `kind=message` no (`409 conversation_resolved`).

## 5. Reglas e invariantes (BD)
- `UNIQUE (conversation_id, seq)`; índice único parcial `(conversation_id, client_message_id)` y `(connection_id, provider_message_id)`.
- `CHECK`: una nota es saliente y sin estado de entrega; cuerpo de 1 a 20000 caracteres.
- RLS forzada; FK compuesta `(tenant_id, conversation_id)`.

## 6. Concurrencia
- 20 envíos simultáneos con distinto `client_message_id` + 10 con el mismo: `seq` 1..N sin huecos ni repetidos, y un solo mensaje para la clave repetida (`TestMessaging_ConcurrentSendsKeepSeqAndIdempotency`, con `-race`).
- El job es idempotente: un mensaje que ya no está `pending` se ignora.

## 7. Contratos
OpenAPI: `listConversationMessages`, `sendConversationMessage`; esquemas `Message`, `MessageList`, `SendMessageRequest`. Errores: `invalid_message` (422), `conversation_resolved` (409), `contact_not_writable` (409).

## 8. Datos
Migración `20261213120000_create_messages.sql`. Job `conversations.deliver_message` (ids, nunca el texto).

## 9–11
UX: en 0015 (composer optimista con `client_message_id`). Observabilidad: ningún log lleva texto de mensajes. Tests: dominio (monotonía), e2e por el router real con simulador y worker (`TestMessaging_EndToEnd`), concurrencia, aislamiento de las 2 operaciones, la tabla y el job (suite 0005).

## 12. Criterios de aceptación
- [x] El mismo mensaje de proveedor con otro `event_id` se guarda una vez.
- [x] Reintento con el mismo `client_message_id` → mismo mensaje (200), sin segundo job.
- [x] El job entrega por el simulador y el mensaje pasa a `sent` con `provider_message_id`.
- [x] `read` no retrocede ante `delivered`/`failed` tardíos; un estado de un mensaje desconocido se ignora.
- [x] Una nota no se encola; en conversación resuelta, el mensaje da 409 y la nota funciona.
- [x] Otra empresa y agentes fuera del inbox: `404`.
