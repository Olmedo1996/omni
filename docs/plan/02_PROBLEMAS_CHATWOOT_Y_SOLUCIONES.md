# 02 · Problemas de Chatwoot y cómo los resolvemos

> Los problemas listados son los que mencionaste y los que la comunidad de Chatwoot reporta con frecuencia (issues y foros sobre mensajes duplicados, conversaciones duplicadas, auto-asignación a agentes offline, reglas en bucle, falta de detección de colisión). **Antes de escribir cada spec, el subagente `researcher` debe enlazar issues concretos** en `docs/research/chatwoot-issues.md`, para validar con evidencia y no de memoria.

La idea central: **la corrección la garantiza PostgreSQL (constraints, transacciones, locks), no la memoria de un proceso Go ni Redis.** Redis solo acelera o coordina cosas efímeras (presencia, "está escribiendo", rate limits).

---

## 1. Mensajes duplicados y "múltiples entradas"

### Causas típicas
1. El proveedor reintenta el webhook (timeout, 5xx o respuesta lenta) → mismo mensaje llega 2+ veces.
2. Dos workers procesan el mismo evento en paralelo.
3. El agente hace doble clic / el navegador reintenta el POST al enviar.
4. Envío saliente: el proveedor aceptó el mensaje pero respondió con timeout → el sistema reintenta y el cliente recibe dos.
5. Eco: algunos proveedores devuelven por webhook el mensaje que *nosotros* enviamos, y se guarda como si fuera nuevo.

### Solución por capas

**Capa 1 · Ingestión (webhook) barata y deduplicada**

```sql
CREATE TABLE webhook_receipts (
  id                     uuid PRIMARY KEY,          -- UUIDv7
  tenant_id              uuid NOT NULL,
  channel_connection_id  uuid NOT NULL,
  provider_event_id      text NOT NULL,             -- id del evento según el proveedor
  payload_ref            text NOT NULL,             -- payload cifrado en S3 o columna bytea cifrada
  received_at            timestamptz NOT NULL DEFAULT now(),
  status                 text NOT NULL DEFAULT 'pending', -- pending|processed|failed|ignored
  UNIQUE (channel_connection_id, provider_event_id)
);
```

Handler HTTP (objetivo p99 < 100 ms):
1. Verificar firma (HMAC del proveedor) → si falla, 401 y métrica.
2. Resolver `channel_connection` por la URL del webhook (token opaco en la ruta), **nunca** por un tenant del payload.
3. `INSERT ... ON CONFLICT (channel_connection_id, provider_event_id) DO NOTHING` **+ encolar el job en la misma transacción** (River `InsertTx`).
4. Responder 200. Si era duplicado, también 200 (el proveedor deja de reintentar).

**Capa 2 · Mensaje único por id del proveedor**

```sql
CREATE UNIQUE INDEX messages_provider_uniq
  ON messages (channel_connection_id, provider_message_id)
  WHERE provider_message_id IS NOT NULL;
```
Aunque dos workers procesen el mismo evento, solo uno inserta el mensaje. El otro recibe conflicto y termina sin efectos secundarios.

**Capa 3 · Envío saliente idempotente desde la UI**

El frontend genera un `client_message_id` (UUID) **al componer** el mensaje y lo reutiliza en cada reintento:

```sql
CREATE UNIQUE INDEX messages_client_uniq
  ON messages (conversation_id, client_message_id)
  WHERE client_message_id IS NOT NULL;
```
Doble clic o reintento de red = mismo mensaje. La UI hace *optimistic update* con ese mismo id y lo reconcilia con el evento WebSocket. Para la API pública: cabecera `Idempotency-Key` con tabla `idempotency_keys (tenant_id, key, request_hash, response, expires_at)`.

**Capa 4 · Salida hacia el proveedor con resultado incierto**

Estados de entrega del mensaje saliente:

```
queued → sending → accepted → sent → delivered → read
                 ↘ failed (definitivo)
                 ↘ unknown (timeout: NO reenviar a ciegas)
```
- Si el proveedor soporta idempotencia (p. ej. id de cliente), se envía siempre con la misma clave.
- Si responde con timeout → estado `unknown`; un job de **reconciliación** consulta el estado (si la API lo permite) o espera al webhook de estado; tras N minutos sin confirmación, se marca `failed` y **el agente decide** reenviar (botón visible en la UI). Esto es mejor que duplicar mensajes al cliente final.

**Capa 5 · Ecos**
Al enviar guardamos `provider_message_id` devuelto. Si luego llega un webhook con ese id, el índice único lo convierte en actualización de estado, no en mensaje nuevo.

### Tests obligatorios (en la spec)
- Mismo webhook ×10 en paralelo → 1 mensaje, 1 evento de realtime, 1 ejecución de automatización.
- Worker muere a mitad del procesamiento → el job se reintenta y el resultado es idéntico.
- `POST /messages` ×2 con el mismo `client_message_id` → 1 mensaje.
- Timeout del proveedor en envío → estado `unknown`, sin reenvío automático.

---

## 2. Race conditions al crear/actualizar conversaciones

### Caso A: dos primeros mensajes del mismo contacto llegan a la vez → dos conversaciones

Solución: **índice único parcial** que hace imposible tener dos conversaciones abiertas para el mismo contacto en el mismo inbox (cuando el inbox está configurado así, ver decisión D1):

```sql
CREATE UNIQUE INDEX conversations_one_active_per_contact
  ON conversations (inbox_id, contact_id)
  WHERE status IN ('open', 'pending', 'snoozed') AND single_active = true;
```

Algoritmo "find-or-create" sin carrera:
```sql
-- dentro de la transacción del worker
INSERT INTO conversations (id, tenant_id, inbox_id, contact_id, status, single_active, ...)
VALUES ($1, $2, $3, $4, 'open', true, ...)
ON CONFLICT DO NOTHING
RETURNING id;
-- si no devolvió fila → SELECT la conversación activa existente
```
Igual para el contacto: `UNIQUE (tenant_id, channel_connection_id, external_id)` en `contact_identities`.

### Caso B: llega un mensaje mientras un agente resuelve la conversación
Orden determinista por **bloqueo de fila de la conversación**: toda operación que cambia la conversación (nuevo mensaje, cambio de estado, asignación) hace `SELECT ... FOR UPDATE` sobre la fila (o un `UPDATE` atómico). Se serializan por conversación, pero conversaciones distintas van en paralelo. Regla de dominio: un mensaje entrante sobre una conversación `resolved` aplica la política D2 (reabrir o crear nueva) dentro de esa misma transacción.

### Caso C: orden de mensajes
Secuencia por conversación asignada por el servidor:
```sql
UPDATE conversations
   SET last_seq = last_seq + 1, last_activity_at = now()
 WHERE id = $1
RETURNING last_seq;          -- este UPDATE ya bloquea la fila: secuencia sin huecos ni duplicados
INSERT INTO messages (..., seq) VALUES (..., $last_seq);
UNIQUE (conversation_id, seq)
```
El timeline se ordena por `seq`. El `provider_timestamp` se guarda aparte y se muestra, pero no decide el orden canónico. (Si un mensaje antiguo llega tarde, se muestra con su hora real y una marca "recibido tarde".)

### Caso D: estados de entrega fuera de orden (llega `delivered` antes que `sent`)
Transiciones monótonas: cada estado tiene un rango y solo se actualiza si sube:
```sql
UPDATE messages SET delivery_status = $new, delivery_rank = $rank
 WHERE id = $id AND delivery_rank < $rank;
```
`failed` es un caso especial que se registra en `message_delivery_events` para el timeline.

### Caso E: actualizaciones concurrentes desde la UI (dos supervisores cambian prioridad/etiquetas)
**Concurrencia optimista**: columna `version int`. La API devuelve `ETag: "v12"`; los `PATCH` envían `If-Match`. `UPDATE ... WHERE id=$1 AND version=$2` → si 0 filas, `409 Conflict` y la UI muestra "alguien cambió esto, recargando". Para etiquetas (sets) mejor operaciones idempotentes `add_label`/`remove_label` en vez de "reemplazar lista".

### Herramientas
- `go test -race` detecta carreras **en memoria** de Go, no en la base de datos.
- Para carreras de BD: tests de integración con Testcontainers que lanzan N goroutines contra PostgreSQL real con `sync.WaitGroup` + barrera, y comprueban invariantes (ver plantilla en el skill `concurrency-test` del kit).

---

## 3. Lock de conversación y colisión de agentes

Chatwoot muestra "está escribiendo", pero dos agentes pueden responder lo mismo al cliente a la vez. Proponemos **dos niveles**:

| Nivel | Qué es | Implementación |
|---|---|---|
| **Propiedad (fuerte)** | Quién es responsable: la asignación | Columna `assignee_id` + `version`. Tomar una conversación ("Claim"): `UPDATE conversations SET assignee_id=$me, version=version+1 WHERE id=$id AND assignee_id IS NULL` → si 0 filas, ya la tomó otro (409 + UI muestra quién). Política por inbox `reply_policy` (D3) decide si un no-asignado puede enviar. |
| **Presencia (blanda)** | Quién está mirando/escribiendo ahora | Redis `SET conv:{tenant}:{id}:viewers:{agent} 1 EX 30` renovado por heartbeat WebSocket; "typing" con TTL 5 s. La UI muestra avatares de quién está mirando y un aviso **"Ana está respondiendo"** encima del editor. Si Redis cae, se pierde el aviso, no la corrección. |

Extra que mejora la UX (no lo tiene Chatwoot de serie): **comprobación previa al envío**. Al enviar, el cliente incluye `last_seen_seq`; si la conversación tiene mensajes salientes más nuevos de otro agente, la API responde `409 stale_conversation` con esos mensajes y la UI pregunta "Otro agente respondió hace 10 s. ¿Enviar igualmente?".

---

## 4. Enrutamiento y asignación automática

### Problemas conocidos
- Asigna a agentes offline o ausentes.
- No respeta capacidad (en Chatwoot la capacidad es función enterprise).
- Round-robin con estado en Redis que se desincroniza.
- Dos workers asignan simultáneamente y superan la capacidad.
- Conversaciones "huérfanas" que nunca se asignan si no hay nadie disponible.

### Diseño

Tabla de carga por agente y su elegibilidad, mantenida transaccionalmente:
```sql
CREATE TABLE agent_load (
  tenant_id        uuid NOT NULL,
  agent_id         uuid NOT NULL,
  team_id          uuid,                 -- o tabla aparte por equipo/inbox
  status           text NOT NULL,        -- online|busy|away|offline (fuente: presencia + manual)
  open_count       int  NOT NULL DEFAULT 0,
  max_open         int  NOT NULL,
  last_assigned_at timestamptz,
  PRIMARY KEY (tenant_id, agent_id)
);
```

Asignación (job `assign_conversation`, idempotente por `conversation_id`):
```sql
BEGIN;
SELECT agent_id FROM agent_load
 WHERE tenant_id = $t AND agent_id = ANY($eligible_agents)   -- miembros del inbox/equipo
   AND status = 'online' AND open_count < max_open
 ORDER BY open_count ASC, last_assigned_at NULLS FIRST        -- least-loaded + round-robin
 FOR UPDATE SKIP LOCKED
 LIMIT 1;
-- si hay agente:
UPDATE conversations SET assignee_id = $agent, version = version + 1
 WHERE id = $conv AND assignee_id IS NULL;                     -- nadie la tomó manualmente mientras tanto
UPDATE agent_load SET open_count = open_count + 1, last_assigned_at = now() WHERE ...;
INSERT outbox/job 'ConversationAssigned';
COMMIT;
```
- `FOR UPDATE SKIP LOCKED` permite muchos workers asignando en paralelo **sin bloquearse** y sin superar capacidad.
- Si no hay agente disponible: la conversación queda en **cola de espera ordenada** (`unassigned_since`). Cuando un agente pasa a `online` o libera capacidad, se dispara `drain_queue(team)` que asigna las más antiguas primero (FIFO, o por prioridad/SLA).
- `open_count` se recalcula periódicamente desde la verdad (`COUNT` de conversaciones) por un job de reconciliación, y se alerta si hay desviación: autocorrección en lugar de deriva silenciosa.
- Estrategias como **interfaz Go** (`AssignmentStrategy`): `manual`, `round_robin`, `least_loaded`, `capacity`, luego `skills` (etiquetas/idioma) y `sticky` (mismo agente que la última vez con ese contacto).
- Presencia: el heartbeat WebSocket actualiza Redis; un job cada ~15 s consolida en `agent_load.status` (con histéresis para no "parpadear").
- Explicabilidad: guardar en `assignment_decisions` por qué se eligió a ese agente (estrategia, candidatos, cargas). Diferenciador para supervisores enterprise.

---

## 5. Reglas automáticas (automation)

### Problemas conocidos
- Bucles: regla A cambia algo que dispara regla B que dispara A…
- Ejecución duplicada ante reintentos (envía dos veces el mismo mensaje automático).
- Poca visibilidad de por qué una regla se ejecutó o no.
- Condiciones limitadas o poco claras.

### Diseño
1. **Disparo por eventos del outbox** (`MessageCreated`, `ConversationCreated`, `ConversationStatusChanged`, `ConversationAssigned`, `LabelAdded`, `SLABreached`, tiempo: "sin respuesta en X min").
2. **Condiciones como AST tipado** guardado en JSON y validado con esquema (no código arbitrario):
   ```json
   {"all": [{"field": "message.content", "op": "contains_any", "value": ["factura", "invoice"]},
            {"field": "conversation.inbox_id", "op": "eq", "value": "…"}]}
   ```
3. **Acciones en lista blanca** (`assign_team`, `add_label`, `set_priority`, `send_message`, `send_webhook`, `snooze`, `resolve`), cada una con su handler Go y validación.
4. **Antibucles**: cada evento lleva `causation_id` y `automation_depth`. Las acciones de automatización generan eventos con `actor = automation:{rule_id}` y `depth+1`. Límite de profundidad (p. ej. 3) y, por defecto, **una regla no se dispara por eventos causados por sí misma**.
5. **Idempotencia**: tabla `automation_executions UNIQUE (rule_id, trigger_event_id)`. Reintentar el job no repite acciones.
6. **Límites**: máx. N ejecuciones por regla y conversación por hora; `send_message` automático respeta la ventana de 24 h de WhatsApp y las plantillas.
7. **Versionado y "dry-run"**: cada cambio crea `rule_version`; modo prueba que evalúa la regla contra las últimas 100 conversaciones y muestra qué habría hecho.
8. **Log de ejecución visible en la UI** de la conversación: "Regla 'Facturas → Equipo Finanzas' asignó al equipo Finanzas (v3)". Esto resuelve la queja de "no sé por qué pasó esto".
9. **Orden**: reglas con prioridad explícita y opción "detener tras esta regla".

---

## 6. Otros problemas que conviene resolver desde el diseño

| Problema | Solución |
|---|---|
| Colas que crecen sin control (Sidekiq en Chatwoot) y bloquean todo | Colas separadas por tipo y prioridad (`ingest`, `outbound:<provider>`, `automation`, `notifications`, `ai`, `bulk`) con concurrencia acotada por cola: un atasco de emails no frena WhatsApp. |
| Escalado de WebSockets (ActionCable) | Proceso `realtime` separado, fanout por Redis pub/sub, buffers por conexión con desconexión de clientes lentos. Ver [03](03_ARQUITECTURA_ESCALA_SEGURIDAD.md). |
| Tokens de proveedor que caducan sin aviso | Módulo `integrations` con estado de salud por conexión, alerta antes de caducar y panel de diagnóstico. |
| Webhooks fallidos sin forma de reintentar | `webhook_receipts` con estado + pantalla de admin "reprocesar" (replay) + DLQ. |
| Búsqueda lenta | PostgreSQL full-text (`tsvector` + índice GIN) por tenant al inicio; motor externo (Meilisearch/OpenSearch) solo si se mide la necesidad. |
| Tenant ruidoso satura a los demás | Rate limit y cuotas por tenant en ingestión y en colas (ver [03 §3](03_ARQUITECTURA_ESCALA_SEGURIDAD.md#3-concurrencia-y-eficiencia-en-go)). |
