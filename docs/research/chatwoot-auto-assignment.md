# Chatwoot: asignación automática de conversaciones (comportamiento)

> Leído en Chatwoot v4.20.3 (solo comportamiento, nada de `enterprise/`, nada de código copiado). Fecha: 2026-12-15. Para la spec [0027](../../specs/0027-auto-assignment/spec.md). Complementa [chatwoot-issues.md §2](chatwoot-issues.md) (15 issues de asignación) y [chatwoot-features.md](chatwoot-features.md) A2–A7, Tm2, F5–F7.

## 1. Qué hace

Chatwoot tiene dos motores que conviven. El inbox usa uno u otro según la marca de cuenta `assignment_v2` (`app/models/inbox.rb:208-210 @v4.20.3`).

**Interruptor por inbox**
- «Enable auto assignment»: «Enable or disable the automatic assignment of new conversations to the agents added to this inbox» (`app/javascript/dashboard/i18n/locale/en/inboxMgmt.json:1293,1303 @v4.20.3`). Por defecto está activo en inboxes nuevos.
- «Auto assignment limit»: «Limit the maximum number of conversations from this inbox that can be auto assigned to an agent» (`inboxMgmt.json:1446-1449 @v4.20.3`). Se guarda en `auto_assignment_config.max_assignment_limit`; quien lo aplica está en `enterprise/` (no leído).

**Quién puede recibir (elegibilidad)**
- Miembros del inbox que estén **conectados** y con `accepts_conversations` activo (`app/models/concerns/inbox_agent_availability.rb:4-6 @v4.20.3`; `app/models/account_user.rb:7 @v4.20.3`, por defecto `true`).
- Disponibilidad manual por persona y cuenta: `online`, `busy`, `offline` (`account_user.rb:10,37 @v4.20.3`). Se elige en el menú del perfil («Set availability», `generalSettings.json:326 @v4.20.3`).
- Presencia: el navegador manda un latido por WebSocket (`app/channels/room_channel.rb:16,49 @v4.20.3`); la persona cuenta como conectada durante 20 s después del último (`lib/online_status_tracker.rb:3,72-78 @v4.20.3`). Con «Mark offline automatically» desactivado (`auto_offline`, `settings.json:413-414 @v4.20.3`) cuenta como conectada aunque no tenga la app abierta (`online_status_tracker.rb:76 @v4.20.3`).
- Si la conversación tiene equipo, solo miembros del inbox que además sean del equipo, y solo si el equipo tiene «Allow auto assign for this team» (`app/models/concerns/auto_assignment_handler.rb:43-56 @v4.20.3`, `teamsSettings.json:119 @v4.20.3`, columna con valor por defecto verdadero en `db/schema.rb:1790 @v4.20.3`). Si el equipo no lo permite, la conversación no se asigna.

**Motor V1 (por defecto)**
- Se dispara al guardar la conversación: al crearla o cuando su estado pasa a abierta, solo si no tiene asignado o el asignado ya no es miembro del inbox, y no tiene bot (`auto_assignment_handler.rb:5-41,58-67 @v4.20.3`).
- Elige por turno rotatorio con una lista en Redis por inbox: el elegido pasa al final; la lista se reconstruye si no coincide con los miembros (`app/services/auto_assignment/inbox_round_robin_service.rb @v4.20.3`).
- Si nadie está conectado, la conversación queda sin asignar y **no se reintenta** cuando alguien se conecta.

**Motor V2 (`assignment_v2`)**
- Tras el commit se encola un job por inbox, con una marca en Redis que evita tener dos en vuelo durante 5 minutos (`auto_assignment_handler.rb:30-35 @v4.20.3`, `app/jobs/auto_assignment/assignment_job.rb:4-23 @v4.20.3`). También se encola al resolver o posponer, para repartir la capacidad que se libera (`auto_assignment_handler.rb:24-27,48-50 @v4.20.3`).
- Un barrido cada 30 minutos encola el job de cada inbox con política (`config/schedule.yml:75-79 @v4.20.3`, `app/jobs/auto_assignment/periodic_assignment_job.rb:4-18 @v4.20.3`).
- El job toma hasta 100 conversaciones abiertas sin asignar (`assignment_job.rb:30 @v4.20.3`, `app/services/auto_assignment/assignment_service.rb:4,35-50 @v4.20.3`):
  - descarta las que no tienen actividad desde hace más de 168 h (`assignment_service.rb:52-66 @v4.20.3`, `app/models/assignment_policy.rb:25 @v4.20.3`);
  - las ordena por creación («Earliest created») o por la última actividad más antigua («Longest waiting»).
- Para cada una filtra agentes conectados, por equipo, y por un **límite de reparto justo**: cuántas asignaciones recibió el agente en una ventana de tiempo (zset en Redis; 100 por hora en una política, 5 cada 5 minutos sin política) (`assignment_service.rb:68-93 @v4.20.3`, `app/services/auto_assignment/rate_limiter.rb:4-31 @v4.20.3`, `db/schema.rb:242-247 @v4.20.3`). Elige por turno rotatorio (`round_robin_selector.rb:4-9 @v4.20.3`).
- Reserva la fila con `FOR UPDATE SKIP LOCKED` sobre una conversación todavía sin asignar, para que dos ejecuciones no la asignen dos veces (`assignment_service.rb:107-123 @v4.20.3`).

**Políticas de asignación (V2)**
- Objeto de cuenta con nombre, descripción, activa, orden (`round_robin`; «Balanced» es enterprise), prioridad (`earliest_created` / `longest_waiting`), antigüedad máxima y reparto justo; se enlaza a inboxes (`assignment_policy.rb:24-38 @v4.20.3`).
- La pantalla muestra las reglas por defecto «Earliest created conversations first» y «Round robin distribution», y «Customize with assignment policy» lleva a planes de pago (`inboxMgmt.json:1454-1460 @v4.20.3`).

## 2. Puntos débiles

- **Estado repartido**: el asignado en PostgreSQL, la rotación, la presencia, el reparto justo y la marca del job en Redis. Si se desincronizan, «no reparte» o «no asigna» sin dejar rastro (issues #11034, #12885).
- **Sin cola real en V1**: si nadie está conectado, nada se asigna y no se reintenta al conectarse (#10685, #15786).
- **Reabrir conserva al asignado** aunque esté desconectado (#7204, #9587).
- **Turno, no carga**: el turno rotatorio no mira cuántas conversaciones tiene cada uno; la capacidad por agente es enterprise (#11034, #13050).
- **El reparto justo cuenta asignaciones en una ventana**, no conversaciones abiertas: un agente que resolvió todo sigue «lleno» hasta que pasa la ventana, y uno con 30 abiertas puede recibir más si la ventana pasó.
- **La marca de 5 minutos descarta disparos**: un evento que llega con un job en vuelo se pierde hasta el barrido de 30 minutos.
- **Sin explicación**: no queda registro de por qué se eligió a alguien ni de por qué una conversación sigue sin asignar.
- **No se puede excluir a un miembro** de la asignación automática sin quitarle el inbox, salvo `accepts_conversations`, que es de la cuenta entera (#10847).

## 3. Qué adopta omni y qué cambia

| Chatwoot | omni (spec 0027) |
|---|---|
| Interruptor por inbox, activo por defecto | Igual, con modo por inbox |
| Turno rotatorio en Redis | Menor carga y, a igual carga, quien recibió hace más tiempo; todo en PostgreSQL |
| Capacidad enterprise | Límite por agente en el inbox, en la base |
| Presencia en Redis, 20 s | Latido en PostgreSQL desde el gateway WebSocket |
| `online` / `busy` / `offline` manual | Igual |
| Sin cola en V1; barrido cada 30 min en V2 | Cola explícita (esperando desde), drenado por eventos de agente y conversación, y barrido de reconciliación corto |
| Job por inbox con marca de 5 min que descarta disparos | Job idempotente por inbox encolado con `InsertTx`; River lo deduplica sin perder disparos |
| Equipo con «Allow auto assign» | Igual |
| Reabrir conserva al asignado | Conserva solo si sigue elegible; si no, vuelve a la cola |
| Sin explicación | Evento en la línea de tiempo y motivo de espera visible |
