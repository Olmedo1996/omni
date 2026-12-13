# 0018 · Prioridad, etiquetas y vista previa en la bandeja

**Estado:** Implemented · **Módulo dueño:** conversations · **Depende de:** 0011, 0012, 0014, 0015 · **Fecha:** 2026-12-13

## 1. Problema
La lista de la bandeja solo muestra nombre, número y estado: para decidir qué abrir hay que entrar en cada conversación. Las referencias (libredesk, Chatwoot; solo comportamiento y diseño, ver `docs/research/libredesk-gap-analysis.md`) muestran en cada fila avatar, nombre, **inicio del último mensaje**, **prioridad**, etiquetas y antigüedad, y en el panel derecho **Acciones** (prioridad, etiquetas) e **Información** (referencia, inicio, primera respuesta).

## 2. Objetivos / No objetivos
- Objetivo: prioridad (`none|low|medium|high|urgent`), etiquetas libres, vista previa del último mensaje, primera respuesta; fila de lista y panel derecho rediseñados.
- No objetivos (specs propias): equipos y asignación a equipo, SLA con alertas, vistas guardadas/compartidas, menciones, macros, respuestas guardadas con `/`, orden por prioridad. Se necesita un catálogo (equipos, SLA) o un módulo nuevo; no se maquetan pestañas vacías.

## 3. Datos (migración nueva, compatible hacia atrás)
- `conversations`: `priority` (default `none`), `last_message_preview` (≤ 160), `last_message_direction`, `first_reply_at`.
- `conversation_tags(tenant_id, conversation_id, tag)`, PK `(conversation_id, tag)`, FK compuesta con `ON DELETE CASCADE`, RLS del patrón de la spec 0002. La etiqueta se guarda en minúsculas y recortada (CHECK). Sin catálogo de etiquetas: son palabras libres y las sugerencias salen de las más usadas.

**Vista previa desnormalizada a propósito.** La lista no debe leer `messages` por fila. Se escribe en la misma transacción que guarda el mensaje, con el bloqueo de fila que ya tiene el emisor (`RecordIncoming`, `Send`), así que nunca discrepa de la línea de tiempo. Las notas internas **no** son vista previa ni cuentan como respuesta. Se colapsan los espacios y se corta a 140 caracteres.
`first_reply_at` solo lo fija el primer mensaje (no nota) de una persona (`COALESCE`), y no se mueve después.

## 4. API
| Operación | Detalle |
|---|---|
| `PUT /api/v1/conversations/{id}/priority` | `{priority}`; `If-Match` obligatorio (428 si falta, 409 `version_conflict`); sube `version`; repetir la misma prioridad no cambia nada. Valor desconocido → 422 `invalid_priority`. Permiso `conversations.write`. |
| `PUT /api/v1/conversations/{id}/tags` | `{tags:[…]}`: el conjunto pasa a ser exactamente ese (normalizado, sin repetidos, máx. 10 de 32 caracteres; si no, 422 `invalid_tags`). Idempotente. **No** sube `version`: una etiqueta no entra en conflicto con un cambio de estado. |
| `GET /api/v1/conversations/tags` | Las 50 etiquetas más usadas en las bandejas visibles para la persona. |
| `Conversation` (schema) | + `priority`, `tags`, `last_message_preview`, `last_message_direction`, `first_reply_at`. |

Las listas cargan las etiquetas con **una** consulta por página (`ANY(ids)`), sin N+1. Cambiar prioridad o etiquetas publica `conversation.updated` (solo ids) para que otras pestañas se refresquen.

## 5. Seguridad y concurrencia
- Tenant de la sesión; consultas con `tenant_id`; las operaciones comprueban que la bandeja sea visible (404 igual que si no existe). Declaradas en `tests/isolation` (`setConversationPriority`, `setConversationTags`, `listConversationTags`) y tabla `conversation_tags` sembrada.
- La prioridad usa el bloqueo de fila + versión (ADR-0022). Las etiquetas se reemplazan bajo el mismo bloqueo de fila: dos reemplazos simultáneos se serializan y gana el último, nunca queda un conjunto mezclado (test de concurrencia).
- La vista previa contiene texto del cliente: solo va en la respuesta de la API (ya autenticada y limitada a bandejas visibles); no se registra en logs ni en eventos realtime.

## 6. Frontend
- **Fila:** avatar con iniciales, nombre, antigüedad corta (`5m`, `3h`, `20d` con `Intl.RelativeTimeFormat`), vista previa (flecha si respondimos nosotros), marca de prioridad (cuatro barras con texto accesible), número, hasta 3 etiquetas y "+N".
- **Panel derecho** (`ContactPanel` recibe la conversación): contacto · **Acciones de la conversación** (Select de prioridad shadcn y editor de etiquetas con sugerencias) · **Información** (referencia, estado, inicio, primera respuesta).
- Editor de etiquetas props-only: Enter, coma o salir del campo añaden; ✕ o Backspace quitan; límites visibles.

## 7. Cómo probarlo en local
1. `make dev`, entra como administrador y crea una bandeja **Simulator** (como en la spec 0017, §10).
2. Envía mensajes: `scripts/send-test-webhook.sh '<URL del webhook>' <secreto> ana "Hola, necesito ayuda con mi factura"`.
3. En la bandeja verás la fila con avatar "A", el texto del mensaje y su antigüedad.
4. Ábrela, toma la conversación y responde: la fila muestra tu respuesta con la flecha ↩ y, en **Información**, la **primera respuesta**. Escribe una nota interna: no cambia la vista previa.
5. Panel derecho → **Prioridad: Alta**: aparece la marca naranja en la fila. **Etiquetas**: escribe `facturación` + Enter; sale como chip en la fila. Abre otra conversación y escribe `fa`: el navegador sugiere `facturación`.
6. Conflicto de versiones: abre la misma conversación en dos pestañas, resuelve en una y cambia la prioridad en la otra: aviso de que cambió y se recarga.
7. Tests: `make check`; con Docker `go test -tags=integration ./internal/bootstrap -run ConversationMetadata`; `pnpm --filter dashboard test -- conversations`.
