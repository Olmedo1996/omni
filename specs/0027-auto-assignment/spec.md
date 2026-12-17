# 0027 · Asignación automática

**Estado:** Approved (Diego, 2026-12-15) · **Módulo dueño:** assignments (nuevo; el dueño de la conversación sigue en conversations y se cambia por su paquete raíz) · **Depende de:** 0011, 0014, 0018, 0019 · **Fecha:** 2026-12-15

> Backlog: línea 0026 `auto-assignment` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs) (A2–A5, A7, Tm2). Lleva el número 0027 porque 0026 ya es la de acciones masivas.
> Referencias: [chatwoot-auto-assignment](../../docs/research/chatwoot-auto-assignment.md) (comportamiento de Chatwoot v4.20.3), [chatwoot-issues](../../docs/research/chatwoot-issues.md) §2, [02 §4](../../docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#4-enrutamiento-y-asignación-automática), [DOMAIN_MODEL](../../docs/DOMAIN_MODEL.md) §8 y preguntas 4 y 7, [ADR-0030](../../docs/adr/0030-conversation-ownership.md). Solo comportamiento; no se copia código.

## 1. Problema
Hoy una conversación nueva queda sin asignar hasta que alguien la «Toma» o un supervisor la reparte. Con un equipo de 3 a 10 agentes eso significa conversaciones que esperan sin dueño, agentes que eligen las fáciles y otros con demasiadas.

Chatwoot asigna solo, pero con fallos conocidos ([análisis](../../docs/research/chatwoot-auto-assignment.md) §2):
- asigna por turno sin mirar la carga;
- la capacidad es de pago;
- si nadie está conectado, la conversación no se asigna nunca;
- al reabrir conserva a un dueño desconectado;
- el estado vive repartido entre la base y Redis y se desincroniza sin dejar rastro.

## 2. Objetivos / No objetivos
**Objetivos**
- **Asignación automática por inbox**, que el administrador activa o desactiva.
- **Reparto por carga**: gana el agente elegible con menos conversaciones activas; a igual carga, quien recibió una hace más tiempo.
- **Límite por agente** en cada inbox (opcional).
- **Disponibilidad del agente**: «En línea», «Ocupado» y «Desconectado», elegida por la persona, más la presencia real (si cerró la app, no recibe).
- **Cola de espera**: si nadie puede recibir, la conversación espera y se asigna sola en cuanto alguien se conecta o se libera, la que más espera primero.
- **Equipos**: si la conversación tiene equipo, solo reciben sus miembros, y el equipo puede desactivarlo.
- **Reabrir y perder acceso**: si el dueño ya no es elegible, la conversación vuelve a la cola.
- **Explicación**: la línea de tiempo dice «Asignada automáticamente a Ana» y una conversación en espera dice por qué.
- Todo en PostgreSQL; nada de estado de reparto en Valkey.

**No objetivos**
- Políticas con nombre compartidas entre inboxes (en Chatwoot, de pago). Cada inbox guarda sus ajustes.
- Reparto por habilidades, idioma o «mismo agente que la última vez» (`skills`, `sticky`): después.
- Devolver a la cola si el dueño no responde en X minutos (Chatwoot #13516): es un disparador de automatizaciones, spec 0028.
- Horarios laborales: spec 0029.
- Asignar a bots: con los bots (F5/F6).
- Informes de carga por agente: spec 0032, que leerá los eventos de esta.

## 3. Actores, tenant y permisos
- **Administrador**: activa la asignación automática de un inbox y fija su límite por agente; activa o desactiva la asignación automática de un equipo; excluye a un miembro del inbox de la asignación automática.
- **Supervisor**: ve la cola de espera y los motivos; puede reasignar como hoy (ADR-0030).
- **Agente**: elige su disponibilidad; recibe conversaciones de los inboxes de los que es miembro.
- **Sistema**: el job de asignación actúa en nombre del sistema; queda como actor «Asignación automática» en la línea de tiempo.
- El tenant sale siempre de la conversación, del inbox o de la sesión; el job lo recibe en sus argumentos y abre la transacción con `tx.WithTenant`.

## 4. Flujos
### Principal: llega un mensaje nuevo
1. Entra un mensaje de un contacto nuevo por WhatsApp; se crea la conversación sin asignar en un inbox con asignación automática.
2. En la misma transacción se encola el job de asignación del inbox (`InsertTx`).
3. El job toma la conversación que más espera, calcula los agentes elegibles (miembros del inbox, no excluidos, «En línea», conectados, bajo el límite y, si hay equipo, del equipo) y elige al de menor carga.
4. La asigna, registra el evento «Asignada automáticamente» y avisa en tiempo real. Ana la ve en «Mías».

### Nadie disponible
1. Son las 3 de la mañana y nadie está conectado. La conversación queda sin asignar.
2. En la lista aparece en «Sin asignar» con el motivo «En espera: nadie conectado».
3. A las 9, Ana abre la app. Su primer latido la pasa a conectada y encola el job de sus inboxes.
4. El job reparte la cola, la que más espera primero, hasta que nadie tenga hueco.

### Se libera capacidad
- Ana tiene el límite de 5 en WhatsApp y resuelve una. Se encola el job de los inboxes de Ana y recibe la siguiente que espera.
- Lo mismo al transferir una a otra persona, al devolverla a la cola o al pasar de «Ocupado» a «En línea».

### Devolver a la cola
- Ana devuelve una conversación a la cola («Asignar a nadie»). La asignación automática la reparte, pero no se la vuelve a dar a Ana: si es la única elegible, espera.

### Reabrir
- El cliente escribe de nuevo en una conversación resuelta y se reabre con su dueño. Si el dueño sigue siendo elegible (miembro, conectado, no «Desconectado»), la conserva. Si no, la conversación vuelve a la cola y se reparte.

### Pierde acceso
- Sacan a Ana del inbox o de la empresa. Sus conversaciones activas de ese inbox vuelven a la cola y se reparten (A7).

### Fallos
- El job falla a mitad: cada conversación se asigna en su propia transacción; lo hecho queda hecho y River reintenta el resto.
- Alguien toma la conversación a mano mientras el job decide: el job solo asigna si sigue sin dueño (`WHERE assignee_id IS NULL`); si no, la salta.
- Dos jobs de inboxes distintos eligen a Ana a la vez: el bloqueo de la fila de disponibilidad de Ana los ordena y el segundo vuelve a contar su carga antes de asignar.

## 5. Reglas de negocio e invariantes
1. Solo se asignan solas las conversaciones `open` sin dueño de un inbox con asignación automática activa. `pending`, `snoozed` y `resolved` no entran en la cola.
2. **Elegible** = miembro del inbox, no excluido de la asignación automática en ese inbox, disponibilidad «En línea», conectado (latido en los últimos 90 s) y bajo el límite del inbox. Si la conversación tiene equipo: además miembro del equipo, y el equipo con asignación automática activa; si el equipo la tiene desactivada, la conversación espera con el motivo «El equipo no reparte solo».
3. **Carga** = conversaciones activas `open` y `pending` asignadas a la persona en toda la empresa. El **límite** del inbox cuenta solo las de ese inbox.
4. **Elección**: menor carga; a igual carga, quien recibió una asignación automática hace más tiempo (o nunca); a igualdad, el id menor (determinista).
5. **Orden de la cola**: prioridad (`urgent` > `high` > `medium` > `low` > `none`) y, dentro, quien más espera (`waiting_since`, el momento en que quedó sin dueño).
6. No se asignan solas las conversaciones sin actividad desde hace más de 7 días; quedan en «Sin asignar» para hacerlo a mano.
7. Quien devolvió una conversación a la cola no la recibe de vuelta por asignación automática.
8. «Ocupado» conserva lo que tiene y no recibe nuevas. «Desconectado» tampoco recibe; al reabrir, sus conversaciones vuelven a la cola (regla de reabrir).
9. Asignar a mano, «Tomar» y transferir no miran el límite (como hoy); el límite solo frena a la asignación automática.
10. Desactivar la asignación automática de un inbox no quita dueños: solo deja de repartir.

## 6. Concurrencia e idempotencia
- **Un job por inbox a la vez**: `assign_inbox` con `UniqueOpts{ByArgs, ByState: available, scheduled, retryable}`. Un disparo mientras el job corre encola uno nuevo que se ejecuta después; ningún disparo se pierde (a diferencia de la marca de 5 minutos de Chatwoot).
- Cada conversación en su transacción:
  1. `SELECT … FROM conversations WHERE id = $1 AND assignee_id IS NULL AND status = 'open' FOR UPDATE SKIP LOCKED`; si no vuelve fila, se salta.
  2. Lista de candidatos con su carga (una consulta).
  3. Para el mejor, `SELECT … FROM agent_availability WHERE … FOR UPDATE`; se vuelven a comprobar disponibilidad, presencia y límite contando en ese momento. Si ya no cabe, se prueba el siguiente.
  4. `UPDATE conversations SET assignee_id, assigned_at, version = version + 1`, evento `auto_assigned`, aviso realtime (NOTIFY en la misma transacción).
- La carga se cuenta en el momento con `COUNT` bajo el índice `conversations_assignee`; no hay contador `open_count` que pueda desviarse ni job de reconciliación de contadores.
- Repetir el job no repite nada: lo ya asignado deja de cumplir `assignee_id IS NULL`.
- Presencia: cada réplica actualiza en un solo `UPDATE` cada 30 s el `last_seen_at` de las personas con WebSocket abierto. Si una persona pasa de «no conectada» a conectada, la misma sentencia lo detecta (`RETURNING` del valor anterior) y encola el job de sus inboxes.
- **Barrido de seguridad** cada 2 minutos (`PeriodicJob`): encola el job de cada inbox con conversaciones en espera. Cubre la desconexión (que no tiene evento) y cualquier disparo que faltara.

## 7. Contratos
**API (OpenAPI)**
- `GET /api/v1/me/availability` y `PUT /api/v1/me/availability` `{status: online|busy|offline}`. Cualquier miembro, para sí.
- `PATCH /api/v1/inboxes/{id}` añade `auto_assign` y `auto_assign_max_per_agent` (null = sin límite) (administrador, con `If-Match`, como el resto de ajustes del inbox).
- `PATCH /api/v1/inboxes/{id}/members/{user_id}` (nuevo; hoy solo hay alta y baja) con `{auto_assign: bool}` (administrador).
- `PATCH /api/v1/teams/{id}` añade `auto_assign: bool` (administrador).
- `GET /api/v1/inboxes/{id}/assignment-queue`: conversaciones en espera con su motivo y cuánto llevan; y las personas del inbox con disponibilidad, conexión, carga y límite (supervisor o administrador).
- La vista de conversación añade `waiting_reason` (solo si está en espera) con uno de: `nobody_online`, `all_at_limit`, `team_disabled`, `too_old`, `only_previous_owner`.
- Errores: 409 por `If-Match` viejo; 422 si `auto_assign_max_per_agent` no está entre 1 y 100.

**Eventos**
- `ConversationAutoAssigned` (conversación, inbox, persona, carga y candidatos en el momento) y `AssignmentSkipped` (conversación, motivo). Sin texto de mensajes.
- `AgentAvailabilityChanged` (persona, estado).

**Realtime**
- `conversation.updated` como en cualquier cambio de dueño; `availability.updated` para que el menú de la persona y la pantalla de cola se refresquen.

## 8. Datos
- Tabla nueva `agent_availability(tenant_id, user_id, status, last_seen_at, last_auto_assigned_at, updated_at)`, clave `(tenant_id, user_id)`, FK a `memberships` con `ON DELETE CASCADE`, RLS. Una fila por persona y empresa; se crea con `ON CONFLICT DO NOTHING` la primera vez.
- `inboxes`: `auto_assign boolean NOT NULL DEFAULT false`, `auto_assign_max_per_agent smallint NULL CHECK (1..100)`.
- `inbox_members`: `auto_assign boolean NOT NULL DEFAULT true`.
- `teams`: `auto_assign boolean NOT NULL DEFAULT true`.
- `conversations`: `waiting_since timestamptz NULL` (se pone al quedar sin dueño, se limpia al asignar) y `waiting_reason text NULL`; índice parcial `(tenant_id, inbox_id, priority_rank, waiting_since) WHERE assignee_id IS NULL AND status = 'open'`.
- `conversation_events.kind` admite `auto_assigned` y `returned_to_queue` (migración nueva que amplía el `CHECK`).
- Retención: lo de siempre; no hay tabla de decisiones aparte, la explicación va en el evento de la línea de tiempo.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Interruptor | `inboxes.enable_auto_assignment` | `inboxes.auto_assign` | Igual |
| Límite | `auto_assignment_config.max_assignment_limit` (enterprise) | `auto_assign_max_per_agent` | En el núcleo, columna tipada |
| Elección | Lista rotatoria en Redis | Menor carga contada en PostgreSQL | Sin estado que se desincronice; reparte por carga (#11034) |
| Disponibilidad | `account_users.availability` + presencia en Redis | `agent_availability` con `last_seen_at` | Una sola fuente; el bloqueo de la fila ordena la capacidad |
| Excluir a alguien | `accepts_conversations` (toda la cuenta) | `inbox_members.auto_assign` | Por inbox (#10847) |
| Equipo | `teams.allow_auto_assign` | `teams.auto_assign` | Igual |
| Cola | Ninguna (V1), barrido cada 30 min (V2) | `waiting_since` + drenado por eventos + barrido de 2 min | Asigna al conectarse (#10685, #15786) |
| Explicación | Ninguna | Evento en la línea de tiempo + `waiting_reason` | Saber por qué |

## 9. UX
- **Menú de la persona**: selector de disponibilidad con punto de color (verde «En línea», ámbar «Ocupado», gris «Desconectado»). Atajo en la paleta: «Cambiar disponibilidad».
- **Ajustes del inbox → Asignación**: interruptor «Asignar conversaciones automáticamente», campo «Máximo por agente» (vacío = sin límite) y la lista de miembros con su casilla «Recibe automáticamente». Texto de ayuda con las reglas: menor carga primero, la que más espera primero.
- **Ajustes del equipo**: casilla «Repartir automáticamente entre los miembros».
- **Lista de conversaciones**: en «Sin asignar», una línea discreta con el motivo de espera.
- **Línea de tiempo**: «Asignada automáticamente a Ana (2 activas)» y «Vuelve a la cola: Ana está desconectada».
- **Pantalla de cola** (supervisor, desde el inbox): quién está en línea, su carga y límite, y las conversaciones en espera con su motivo. Estados vacío («Nadie en espera»), cargando y error.
- Principios de `docs/design/UX_PRINCIPLES.md`: nada bloquea el trabajo manual; «Tomar» sigue igual.

## 10. Observabilidad y auditoría
- Métricas: `omni_auto_assign_total{result=assigned|skipped,reason}`, `omni_assignment_queue_waiting` por tenant (gauge del barrido) y duración del job.
- Logs: ids y motivos; nunca texto de mensajes ni nombres de contactos.
- Auditoría: cada asignación automática y cada vuelta a la cola queda en la línea de tiempo con actor sistema. Los cambios de ajustes de inbox, equipo y miembro quedan en el log estructurado con quién y cuándo (omni no tiene aún registro de auditoría propio).

## 11. Tests
- **Unitarios**: elección (carga, empate, id), orden de la cola, motivos de espera, reglas de reabrir.
- **Integración**: llegada con agente disponible; nadie conectado y drenado al conectarse; límite; equipo; devolver a la cola; reabrir con dueño desconectado; perder acceso; desactivar el inbox; antigüedad de 7 días.
- **Concurrencia**: dos jobs de inboxes distintos con un límite de 1 para Ana no le dan 2; «Tomar» a mano mientras el job decide deja un solo dueño; 50 conversaciones y 3 agentes terminan repartidas sin pasar el límite.
- **Aislamiento** (`tests/isolation`): las operaciones nuevas (`me/availability`, cola de asignación, ajustes) y la tabla `agent_availability` se declaran; el job no asigna a una persona de otra empresa aunque el id se cuele.
- **E2E**: un agente en línea recibe sola una conversación de WhatsApp de prueba; al pasar a «Ocupado» la siguiente queda en espera con su motivo.

## 12. Criterios de aceptación
- [ ] Dado un inbox con asignación automática y Ana y Bruno en línea, cuando llega una conversación nueva, entonces se asigna al que tiene menos activas y la línea de tiempo lo dice.
- [ ] Dado que nadie está conectado, cuando llegan 3 conversaciones, entonces esperan con el motivo «nadie conectado», y cuando Ana abre la app se le asignan en orden de espera hasta su límite.
- [ ] Dado un límite de 2, cuando Ana tiene 2 activas en el inbox, entonces no recibe más hasta resolver una.
- [ ] Dada una conversación con equipo «Facturación», cuando se reparte, entonces solo la reciben miembros de Facturación.
- [ ] Dado que Ana devuelve una conversación a la cola, entonces la asignación automática no se la vuelve a dar.
- [ ] Dada una conversación resuelta de Ana, cuando el cliente escribe y Ana está desconectada, entonces vuelve a la cola y la recibe otro.
- [ ] Dado «Ocupado», Ana conserva sus conversaciones y no recibe nuevas.
- [ ] Dos asignaciones simultáneas nunca pasan el límite de una persona.

## 13. Rollout
- Los inboxes existentes quedan con la asignación automática **desactivada** (`DEFAULT false` en la migración); los nuevos se crean activados desde la API de creación.
- Todos los miembros empiezan «En línea»; la presencia decide si de verdad reciben.
- Sin marca de función: el interruptor del inbox hace de marca.

## 14. Clarificaciones
- **2026-12-15 (Diego):** aprobó las 8 recomendaciones de §15 («Aprobar las 8»): menor carga y, a igual carga, quien recibió hace más; límite por inbox contando `open` y `pending` de ese inbox; estado elegido más presencia de 90 s; presencia en PostgreSQL; al reabrir conserva al dueño si sigue elegible; cola por prioridad y espera, fuera lo de más de 7 días sin actividad; casilla «Recibe automáticamente» por miembro; desactivada en los inboxes existentes y activada en los nuevos.

## 15. Preguntas abiertas (decididas el 2026-12-15, ver §14)
1. **¿Cómo elige a la persona?** Opciones: (a) menor carga y, a igual carga, quien recibió hace más tiempo; (b) turno rotatorio puro, como Chatwoot; (c) que cada inbox elija entre las dos. **Recomiendo (a)**: es la queja más repetida de Chatwoot (#11034, #13050), con un equipo pequeño el turno puro deja a alguien con muchas, y (a) ya se comporta como turno cuando todos tienen la misma carga.
2. **¿Dónde va el límite por agente y qué cuenta?** Opciones: (a) por inbox, contando las activas (`open` y `pending`) de ese inbox, como Chatwoot; (b) uno por persona para toda la empresa. **Recomiendo (a)**: se configura donde se activa la asignación, permite límites distintos por canal y no necesita pantalla de personas nueva. Las pospuestas no cuentan porque no esperan al agente.
3. **¿Cómo se sabe si alguien está disponible?** Opciones: (a) estado elegido («En línea», «Ocupado», «Desconectado») y además presencia real: con la app cerrada más de 90 s no recibe; (b) solo el estado elegido; (c) solo la presencia. **Recomiendo (a)**: es lo que hace Chatwoot por defecto, evita asignar a quien se fue sin cambiar el estado (#7204) y deja «Ocupado» para quien está pero no quiere más.
4. **¿Dónde se guarda la presencia?** Opciones: (a) en PostgreSQL, un `UPDATE` por réplica cada 30 s; (b) en Valkey con TTL, como dice el plan. **Recomiendo (a)**: con 3 a 10 agentes es una escritura cada 30 s, permite bloquear la fila al asignar para respetar el límite, y no hace falta Valkey en desarrollo (hoy es opcional). Si un día pesa, se mueve.
5. **¿Qué pasa al reabrir si el dueño no está?** Opciones: (a) conserva al dueño si sigue elegible y, si no, vuelve a la cola; (b) siempre conserva al dueño, como Chatwoot; (c) siempre vuelve a la cola. **Recomiendo (a)**: el cliente sigue con quien lo atendió cuando es posible y no espera a alguien que no está (#7204, #9587). Responde la pregunta 4 de DOMAIN_MODEL.
6. **¿En qué orden se reparte la cola y qué queda fuera?** Opciones: (a) prioridad primero y, dentro, la que más espera; se dejan fuera las que llevan más de 7 días sin actividad; (b) solo por tiempo de espera, sin excluir nada. **Recomiendo (a)**: ya tenemos prioridad (0018) y lo urgente no debe esperar detrás de lo viejo; excluir lo muy viejo evita que un agente reciba 40 conversaciones abandonadas al conectarse el lunes (Chatwoot usa el mismo límite de 168 h).
7. **¿Se puede excluir a alguien?** Opciones: (a) casilla por miembro en cada inbox, «Recibe automáticamente», activa por defecto; (b) nada, quien no quiera recibir se pone «Ocupado». **Recomiendo (a)**: un administrador o supervisor que ve el inbox no debería recibir conversaciones nunca, y «Ocupado» depende de acordarse (#10847).
8. **¿Activada por defecto?** Opciones: (a) desactivada en los inboxes que ya existen y activada en los nuevos; (b) desactivada siempre hasta que el administrador la active; (c) activada en todos. **Recomiendo (a)**: no cambia nada sin avisar en lo que ya funciona, y quien crea un inbox nuevo la tiene lista como en Chatwoot.

## 16. Notas de implementación (2026-12-15)
- **Módulo.** `internal/modules/assignments` guarda la disponibilidad y la presencia, elige a la persona y corre el job; el dueño lo sigue cambiando `conversations` por su paquete raíz, en la misma transacción del job (una conversación por transacción, `FOR UPDATE SKIP LOCKED` sobre la conversación y `FOR UPDATE` sobre la fila de disponibilidad de la persona elegida).
- **Disparos.** El job `assign_inbox` es único por inbox mientras espera. Si un disparo llega cuando ya hay uno en cola o corriendo, se encola además uno de seguimiento para el segundo siguiente (único por inbox y segundo), así un cambio hecho mientras el job corre no queda sin ver; el barrido de 2 minutos cubre lo que quede.
- **Quién dispara.** Una conversación nueva o reabierta sin dueño (también si la empieza un agente sin quedársela), resolver, reasignar, devolver a la cola, cambiar de equipo, ajustes del inbox y de sus miembros, el primer latido de quien se conecta y el paso de «Ocupado» o «Desconectado» a «En línea». Activar el reparto de un equipo no dispara nada: lo recoge el barrido.
- **Devolver a la cola.** Además de «Asignar a nadie», quitarle el equipo a una conversación que vuelve sin dueño también excluye a quien la tenía.
- **Perder la empresa.** La FK de `assignee_id` deja el dueño en `NULL`; un trigger de la migración (`conversations_owner_cleared`) limpia `assigned_at` y pone `waiting_since`, así la conversación entra en la cola. En ese caso no queda evento en la línea de tiempo, porque el cambio lo hace la base de datos.
- **Eventos.** La asignación queda como evento `auto_assigned` (actor sistema, con la carga del momento) y la vuelta a la cola como `returned_to_queue` con su motivo. Lo que no se asigna queda en `waiting_reason` y en la métrica `omni.auto_assign` por resultado y motivo; no hay eventos `AssignmentSkipped` ni `AgentAvailabilityChanged` aparte.
- **Pospuesto.** La web todavía no muestra los eventos de la conversación (igual que en la 0024), así que las líneas «Asignada automáticamente a Ana» y «Vuelve a la cola» se verán cuando exista esa vista. Tampoco hay `availability.updated` en tiempo real: el menú usa la respuesta del `PUT` y la pantalla de cola se actualiza cada 15 s y con «Actualizar».
- **Límite en la API.** `PATCH /inboxes/{id}` recibe `auto_assign_max_per_agent` de 0 a 100, donde 0 quita el límite; la respuesta lo omite cuando no hay límite.
- **Web.** Módulo `assignments` (disponibilidad, punto de color, comandos de la paleta y pantalla de cola). La pestaña **Asignación** del inbox tiene los ajustes, la lista «Quién recibe» y, para administradores y supervisores, la cola. La cola y los adaptadores de webhooks y equipos cargan bajo demanda para que la primera carga quede en 249.7 KB gzip (límite 250 KB de la ADR-0023).
- **E2E.** El recorrido está en `e2e/whatsapp.spec.ts`, después del de acciones masivas, porque necesita conversaciones del Meta falso. Los recorridos de WhatsApp y Telegram que toman una conversación a mano apagan antes la asignación automática de su inbox.
- **Guía de prueba local:** [docs/guides/assignment/README.md](../../docs/guides/assignment/README.md).
