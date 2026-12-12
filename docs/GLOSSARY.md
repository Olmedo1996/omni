# Glosario de omni

> **Para qué sirve:** que specs, código, UI y conversaciones con Claude usen las mismas palabras para lo mismo. Si un término no está aquí, añádelo en el mismo PR que lo introduce.
> **Fuentes:** `docs/PROJECT_CONTEXT.md` §5, `docs/DOMAIN_MODEL.md`, `docs/MESSAGING_AND_CHANNELS.md`, `docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md`, `docs/research/` y las ADR Accepted (`docs/adr/README.md`). Fecha: 2026-12-05.
> **Convención:** la documentación está en español y el código, la API y la base de datos en inglés. La columna **Código** da el nombre en inglés que se usa en paquetes, tablas, eventos y OpenAPI. La columna **Chatwoot** da el término equivalente cuando existe, para leer su código y sus issues sin confundirse.

## 1. Organización y personas

| Término | Código | Definición | Chatwoot | Fuente |
|---|---|---|---|---|
| **Plataforma** | `platform` | El servicio omni completo, ya sea el SaaS que opera Diego o una instalación self-hosted. | Instalación | ADR-0026 |
| **Administrador de plataforma** | `platform_admin` | Persona que opera la instalación (altas de tenants, salud global, soporte). No es un rol dentro de un tenant y no ve conversaciones de clientes por defecto. | Super admin | `MULTITENANCY_SECURITY.md` |
| **Tenant** (organización) | `tenant` | Empresa cliente de omni. Frontera de aislamiento: todo dato de negocio lleva `tenant_id` y RLS lo aplica. El tenant sale siempre de la sesión o de la conexión validada, nunca del payload. | Account | ADR-0006 |
| **Usuario** | `user` | Persona con identidad en la plataforma (email, métodos de login). Es **global**: un solo login por persona, que puede pertenecer a varios tenants. Ser usuario no da acceso a ningún tenant: el acceso lo da la membresía (al registrarse tiene cero). | User | ADR-0031 |
| **Método de autenticación** | `auth_identity` | Forma en que un usuario demuestra quién es: `local` (email y contraseña) hoy; `oidc` (Google, Keycloak…) en la spec 0020. Separado del usuario: un usuario puede tener varios. | Columnas `provider`/`uid` de `users` | ADR-0031, spec 0003 |
| **Sesión** | `session` | Inicio de sesión de un usuario en un navegador, guardado en el servidor y identificado por una cookie `HttpOnly`. Caduca por inactividad o por edad y se puede cerrar desde el perfil. | Token de `devise_token_auth` | ADR-0020, spec 0003 |
| **Membresía** | `membership` | Relación usuario–tenant con un rol. Un usuario elige el tenant activo tras el login. | AccountUser | `PROJECT_CONTEXT.md` §5 |
| **Empresa activa** | `active_tenant_id` | Empresa en la que trabaja una sesión ahora. Se guarda en la sesión, se cambia con el selector y en cada petición se comprueba que la persona sigue siendo miembro. Dos pestañas del mismo navegador comparten la misma. | `account_id` de la URL | spec 0004, ADR-0037 |
| **Invitación** | `invitation` | Oferta de un admin para que un email entre en el tenant con un rol. Caduca a los 7 días, sirve una vez, se puede reenviar o revocar y siempre hay que aceptarla. | Usuario sin confirmar con `inviter_id` | spec 0004 |
| **Código de instalación** | `setup_code` | Código que una instalación nueva escribe en su log para que su operador cree la primera persona admin y el primer tenant en `/setup`. Deja de valer al existir el primer tenant. | Installation onboarding | spec 0004 |
| **Rol** | `role` | Permisos dentro de un tenant. MVP: `admin`, `supervisor`, `agent`. Roles personalizados después (F5). | administrator / agent (+ custom roles enterprise) | `chatwoot-features.md` T4, T6 |
| **Admin** | `admin` | Configura el tenant: inboxes, canales, equipos, miembros, reglas, SLA, métodos de login. | Administrator | ADR-0030, ADR-0031 |
| **Supervisor** | `supervisor` | Dirige la operación diaria: ve todas las conversaciones de sus inboxes/equipos, reasigna siempre, decide solicitudes de traspaso, sigue SLA y reportes. No configura canales ni facturación. **No existe en Chatwoot** de serie. | — | ADR-0030 |
| **Agente** | `agent` | Atiende conversaciones en los inboxes a los que tiene acceso. | Agent | ADR-0030 |
| **Equipo** | `team` | Grupo de agentes al que se asignan conversaciones (p. ej. "Ventas", "Facturación"). | Team | `DOMAIN_MODEL.md` |
| **Disponibilidad** | `availability` | Estado del agente para recibir asignaciones: `online`, `busy`, `away`, `offline`. Mezcla presencia (conexión) y estado manual. | Availability | 02 §4 |
| **Capacidad** | `max_open` | Máximo de conversaciones abiertas que un agente puede tener asignadas a la vez. En Chatwoot es enterprise; en omni es base. | Agent capacity (enterprise) | 02 §4 |
| **Carga** | `agent_load`, `open_count` | Número de conversaciones abiertas asignadas a un agente ahora. Vive en PostgreSQL y se reconcilia con un job. | — (Redis) | 02 §4 |
| **Cliente final** / **contacto** | `contact` | Persona u organización que escribe al tenant por un canal. Pertenece a un tenant. En la UI y en los journeys "cliente final" es la persona; "contacto" es su ficha. | Contact | `DOMAIN_MODEL.md` §4 |
| **Identidad de contacto** | `contact_identity` | Identificador externo del contacto en un canal y conexión concretos (wa_id, chat_id de Telegram, email, id de visitante del widget). Única por `(tenant, connection, external_id)`. Un contacto puede tener varias. | ContactInbox (`source_id`) | `DOMAIN_MODEL.md` §4, `chatwoot-data-model.md` §2.3 |
| **Visitante** | `visitor` | Cliente final anónimo del widget web, identificado solo por un token del navegador hasta que deja email o el sitio lo identifica. | Contact (sin datos) | ADR-0028 |
| **Fusión de contactos** | `contact_merge` | Unir dos contactos que son la misma persona (p. ej. WhatsApp + email). Manual y auditada; nunca automática por nombre. | Merge | `chatwoot-features.md` §6.8 |
| **Bloqueo de contacto** | `blocked_at` | Marca de un contacto cuyos mensajes la ingesta descarta. Guarda quién, cuándo y un motivo opcional. Un agente no puede iniciar conversación con un contacto bloqueado. | `blocked` / "mute" | spec 0007 |
| **Borrado lógico** | `deleted_at` | Un contacto borrado se oculta de las listas pero conserva sus datos; un admin lo restaura, y se restaura solo si vuelve a escribir (salvo bloqueado). | `destroy!` (real) | spec 0007 |
| **Eliminar datos personales** | `erased_at` | Acción irreversible de admin ante una petición legal: vacía nombre, email, teléfono, notas e identidades del contacto y conserva su `id`. Distinta del borrado lógico. | — | spec 0007 |
| **Historial del contacto** | `contact_events` | Registro de cambios de la ficha (creado, editado, bloqueado, borrado…). Guarda nombres de campo, nunca valores. No es la lista de conversaciones. | — | spec 0007 |

## 2. Canales y entrada

| Término | Código | Definición | Chatwoot | Fuente |
|---|---|---|---|---|
| **Canal** | `channel` / `provider` | Familia de comunicación con un proveedor: `whatsapp`, `telegram`, `webchat` (widget), `email`, `simulator`. Orden de implementación: WhatsApp → Telegram → widget → email. | Channel type | ADR-0028 |
| **Conexión de canal** | `channel_connection` | Cuenta concreta y autenticada con un proveedor: un número de WhatsApp, un bot de Telegram, un widget de un sitio, un buzón. Guarda las credenciales cifradas y su estado de salud. | `channel_*` (polimórfico) | ADR-0007, `DOMAIN_MODEL.md` §5 |
| **Inbox** (bandeja de entrada) | `inbox` | Punto de entrada operativo que ven los agentes, asociado a una conexión. Define miembros, horario, política de respuesta y de asignación. | Inbox | `DOMAIN_MODEL.md` §5 |
| **Conexión activa** | `status = active` | Conexión de canal que puede recibir y enviar. Su cuenta del proveedor (`provider` + `external_id`) es única entre las activas de toda la plataforma; al desconectarla queda libre. | — | spec 0008 |
| **Bandeja archivada** | `archived_at` | Inbox retirado de uso (borrado lógico): conserva conversaciones y mensajes, su conexión queda desconectada y su cuenta y nombre quedan libres. No se puede desarchivar desde la app. | Inbox borrado (real) | spec 0008 |
| **Miembro de bandeja** | `inbox_member` | Persona de la empresa con acceso a un inbox. El admin accede a todos sin ser miembro; para la asignación solo cuentan los miembros explícitos. | InboxMember | spec 0008 |
| **Id externo de la conexión** | `external_id` | Identificador **de la cuenta** del proveedor (id del número de WhatsApp, id del bot, dirección del buzón); normalizado, inmutable y no secreto. No es el id del contacto. | `phone_number`, `bot_token` | spec 0008 |
| **Bandeja** (pantalla) | — | Pantalla principal de quien atiende: la lista de conversaciones y la conversación abierta. Reúne las de varios inboxes; no confundir con **inbox**. | Conversations view | spec 0006 |
| **Adaptador** | `adapter` | Implementación Go de un proveedor detrás de interfaces pequeñas (verificar webhook, parsear, enviar, mapear estados). No decide reglas de negocio. | `Channel::*` + servicios | ADR-0007 |
| **Matriz de capacidades** | `capabilities` | Qué soporta cada canal (plantillas, ventana, recibos, reacciones, hilos…). La UI solo ofrece lo que el canal soporta. | — | `docs/channels/CAPABILITIES.md` |
| **Simulador** | `simulator` | Canal falso de primera clase que emite webhooks firmados reales y puede inyectar duplicados, desorden, retrasos y errores. Se usa en tests, demos y carga. | — | ADR-0025 |
| **Widget** (chat web) | `webchat` | Chat embebido en el sitio del tenant (licencia MIT). | Website / web widget | ADR-0027, ADR-0028 |
| **Webhook entrante** | `webhook` | Llamada HTTP del proveedor a omni con un evento. Se verifica (firma o `secret_token`) antes de aceptarlo. | Webhook (de canal) | `MESSAGING_AND_CHANNELS.md` §4 |
| **Recibo de webhook** | `webhook_receipt` | Registro durable del evento recibido, único por id del proveedor. Permite deduplicar, reintentar y reprocesar (replay). | — (Redis `SET NX`) | 02 §1, ADR-0008 |
| **Ingestión** | `ingest` | Proceso que convierte un evento externo en contacto + conversación + mensaje, de forma idempotente y asíncrona. | IncomingMessageService | ADR-0019 |
| **Ventana de atención (24 h)** | `service_window` | En WhatsApp, periodo de 24 h desde el último mensaje del cliente en el que la empresa puede responder libremente. Fuera de ella solo se envían plantillas. | — | ADR-0028 |
| **Plantilla** | `template` | Mensaje preaprobado por el proveedor (WhatsApp) con variables. Necesaria para iniciar o retomar fuera de la ventana. | Template | ADR-0028 |
| **Hilo de email** | `email_thread` | Cadena de correos unida por `Message-ID` / `In-Reply-To` / `References`. En email, cada hilo nuevo puede ser una conversación nueva. | — | ADR-0028, ADR-0029 |

## 3. Conversación y mensajes

| Término | Código | Definición | Chatwoot | Fuente |
|---|---|---|---|---|
| **Conversación** | `conversation` | Unidad de atención entre un contacto y un inbox. Tiene estado, dueño, prioridad, etiquetas y un timeline de mensajes y eventos. | Conversation | `DOMAIN_MODEL.md` §6 |
| **Estado de conversación** | `status` | `open` (abierta), `pending` (pendiente, p. ej. esperando bot o datos), `snoozed` (pospuesta hasta una fecha), `resolved` (resuelta). Las transiciones son métodos de dominio, nunca un campo editable libre. | open / pending / snoozed / resolved | `DOMAIN_MODEL.md` §6 |
| **Conversación activa** | — | La que está `open`, `pending` o `snoozed`. Como máximo una por contacto e inbox (índice único parcial). | "última no resuelta" | ADR-0029 |
| **Reabrir** | `reopen` | Volver a `open` una conversación `resolved` cuando el cliente escribe dentro de la ventana de reapertura (7 días por defecto, por inbox). Pasado ese plazo se crea una nueva. | Reopen | ADR-0029 |
| **Prioridad** | `priority` | `none`, `low`, `medium`, `high`, `urgent`. Ordena cola y vistas. | Priority | `chatwoot-features.md` §2.8 |
| **Etiqueta** | `label` | Marca por tenant aplicada a conversaciones (y contactos). | Label (`tags`) | `chatwoot-data-model.md` §4 |
| **Mensaje** | `message` | Entrada del timeline: entrante (cliente), saliente (agente, bot o regla) o nota interna. | Message | `DOMAIN_MODEL.md` §7 |
| **Dirección** | `direction` | `incoming`, `outgoing`, `internal`. | message_type | `DOMAIN_MODEL.md` §7 |
| **Nota interna** | `internal` | Mensaje visible solo para el equipo; nunca se envía al cliente. Admite menciones. | Private note | `chatwoot-features.md` §2.9 |
| **Mención** | `mention` | `@agente` en una nota interna; genera notificación. | Mention | `chatwoot-features.md` §2.12 |
| **Secuencia** | `seq`, `last_seq` | Número de orden del mensaje dentro de su conversación, asignado en la transacción. Es el orden canónico; el timestamp del proveedor se guarda aparte. | — (`created_at`) | ADR-0021 |
| **Id del proveedor** | `provider_message_id` | Identificador del mensaje en el canal (wamid, `message_id` de Telegram, `Message-ID`). Único por conexión. | `source_id` (no único) | 02 §1 |
| **Id de cliente** | `client_message_id` | Clave de idempotencia que genera la UI al enviar; dos envíos con la misma clave crean un solo mensaje. | `echo_id` (no garantizado) | `chatwoot-issues.md` §5 |
| **Estado de entrega** | `delivery_status` | `pending`, `accepted`, `sent`, `delivered`, `read`, `failed`, `unknown`. Las transiciones son monótonas (no se retrocede de `delivered` a `sent`). `unknown` = el proveedor no confirmó; se reconcilia sin reenviar a ciegas. | sent / delivered / read / failed | 02 §1, `chatwoot-features.md` F12 |
| **Adjunto** | `attachment` | Archivo de un mensaje guardado en almacenamiento S3 genérico; en la BD solo metadatos. | Attachment | ADR-0032 |
| **Timeline** | — | Vista ordenada de mensajes y eventos de una conversación (asignaciones, cambios de estado, reglas ejecutadas). Explica "por qué pasó algo". | Activity messages | `UX_PRINCIPLES.md` §2 |

## 4. Propiedad, asignación y colaboración

| Término | Código | Definición | Chatwoot | Fuente |
|---|---|---|---|---|
| **Dueño** (asignado) | `assignee_id` | Agente responsable de la conversación. Puede no haber ninguno (sin asignar). | Assignee | ADR-0030 |
| **Participante** | `participant` | Agente que colabora sin ser dueño: lee y escribe notas internas. | Participant | ADR-0030 |
| **Política de respuesta** | `reply_policy` | Por inbox. `open` (por defecto, como Chatwoot): cualquier agente del inbox responde. `assignee_only`: solo el dueño responde al cliente. | — | ADR-0030 |
| **Tomar** | `claim` | Acción explícita de asignarse una conversación sin dueño. Atómica: si otro la tomó antes, `409` y la UI muestra quién. | "Assign to me" (sin protección) | ADR-0030, 02 §3 |
| **Traspaso** | `transfer` | El dueño pasa la conversación a otro agente o equipo, con nota opcional. Queda en el timeline. | Reassign | ADR-0030 |
| **Solicitud de traspaso** | `transfer_request` | Un agente pide una conversación ajena; acepta el dueño o decide un supervisor. | — | ADR-0030 |
| **Aviso de colisión** | `collision` | Indicador en tiempo real de quién más mira o escribe en la conversación (presencia en Valkey con TTL). Es ayuda, no garantía. | Typing indicator | ADR-0030, 02 §3 |
| **Comprobación previa al envío** | `last_seen_seq` | Al enviar, la UI manda el último `seq` que vio; si otro agente respondió después, `409 stale_conversation` y la UI pregunta si enviar igualmente. | — | 02 §3 |
| **Asignación automática** | `auto_assignment` | Elección de agente por estrategia (`round_robin`, `least_loaded`, `capacity`; luego `skills`, `sticky`), respetando disponibilidad y capacidad con `FOR UPDATE SKIP LOCKED`. | Auto assignment | 02 §4 |
| **Cola de espera** | `unassigned_since` | Conversaciones sin dueño ordenadas por antigüedad (o prioridad/SLA). Se drena cuando un agente se conecta o libera capacidad. | — | 02 §4 |
| **Drenar la cola** | `drain_queue` | Job que asigna las conversaciones más antiguas de la cola en cuanto hay capacidad. | — | 02 §4 |
| **Decisión de asignación** | `assignment_decision` | Registro de por qué se eligió a un agente (estrategia, candidatos, cargas) o por qué no se asignó. | — | 02 §4 |

## 5. Automatización, productividad y SLA

| Término | Código | Definición | Chatwoot | Fuente |
|---|---|---|---|---|
| **Regla** (automatización) | `automation_rule` | Disparador + condiciones + acciones, con prioridad explícita, versión y opción "detener tras esta regla". | Automation rule | 02 §5 |
| **Disparador** | `trigger` | Evento que evalúa reglas: `MessageCreated`, `ConversationCreated`, `ConversationStatusChanged`, `ConversationAssigned`, `LabelAdded`, `SLABreached` o temporal ("sin respuesta en X min"). | Event | 02 §5 |
| **Condición** | `condition` | Árbol tipado (`all` / `any`) validado con esquema. Nunca código arbitrario. | Conditions (SQL generada) | 02 §5 |
| **Acción** | `action` | Operación de una lista blanca (`assign_team`, `add_label`, `set_priority`, `send_message`, `send_webhook`, `snooze`, `resolve`). | Action | 02 §5 |
| **Ejecución de regla** | `automation_execution` | Registro único por `(regla, evento disparador)`; garantiza que reintentar no repite acciones y alimenta el log visible. | — | 02 §5 |
| **Profundidad / causalidad** | `automation_depth`, `causation_id` | Cadena de eventos que causó otro evento. Limita bucles (p. ej. profundidad 3) y evita que una regla se dispare por sí misma. | — | 02 §5 |
| **Modo prueba** | `dry_run` | Evaluar una regla contra conversaciones recientes sin ejecutar acciones. | — | 02 §5 |
| **Macro** | `macro` | Secuencia de acciones que un agente lanza a mano sobre una conversación. | Macro | `chatwoot-features.md` §2.11 |
| **Respuesta predefinida** | `canned_response` | Texto reutilizable con variables, insertable con `/` en el editor. | Canned response | `UX_PRINCIPLES.md` §1 |
| **Vista guardada** | `saved_view` | Filtro combinable guardado en la URL y compartible ("Mis abiertas", "Sin asignar de WhatsApp"). | Custom filter / folder | `UX_PRINCIPLES.md` §1 |
| **Paleta de comandos** | — | `Ctrl/Cmd+K`: ir a, asignar, resolver, aplicar macro, etiquetar. | Command bar | `UX_PRINCIPLES.md` §1 |
| **SLA** | `sla_policy` | Objetivos de tiempo (primera respuesta, siguiente respuesta, resolución) por inbox o prioridad, con horario laboral. Básico en F4. | SLA (enterprise) | `chatwoot-features.md` §2.11 |
| **Horario laboral** | `business_hours` | Horas de atención por inbox; afecta a SLA y a mensajes automáticos fuera de horario. | Working hours | `chatwoot-features.md` §2.5 |

## 6. Fiabilidad y arquitectura

| Término | Código | Definición | Fuente |
|---|---|---|---|
| **Idempotencia** | — | Procesar dos veces el mismo evento o comando produce el mismo resultado que una vez. Obligatoria en todo procesamiento de mensajes. | `CLAUDE.md`, 02 §1 |
| **Outbox** | `outbox` | Los eventos de dominio y jobs se guardan en la misma transacción que el cambio (River `InsertTx`) y se publican después. | ADR-0008, ADR-0016 |
| **Inbox de eventos** | — | Deduplicación del lado consumidor: cada consumidor registra los eventos que ya procesó. No confundir con el **inbox** de atención. | ADR-0008 |
| **Evento de dominio** | `ConversationAssigned`, … | Hecho que ya ocurrió, con id, versión de esquema, fecha, tenant y agregado. En pasado y en inglés. | `DOMAIN_MODEL.md` §10 |
| **Versión** (concurrencia optimista) | `version` | Contador por agregado editable. La API devuelve ETag y exige `If-Match`; si no coincide, `409`. | ADR-0022 |
| **Rol de proceso** | `api`, `ingest`, `worker`, `realtime` | El mismo binario arranca en uno o varios roles para escalar por separado. | ADR-0019 |
| **Tiempo real** | `realtime` | Gateway WebSocket que empuja cambios a la UI; presencia y typing en Valkey. | ADR-0010 |
| **RLS** | — | Row Level Security de PostgreSQL: segunda barrera de aislamiento de tenant, activada con `tx.WithTenant`. | ADR-0006 |
| **Humano en el bucle** | — | La IA sugiere y el agente aprueba; el envío autónomo requiere opt-in del tenant. | ADR-0015 |

## 7. Términos que evitamos

| Evitar | Usar | Motivo |
|---|---|---|
| "Cuenta" para el cliente de omni | **Tenant** | En Chatwoot `account` es el tenant, y en omni "cuenta" se confunde con la del usuario o la del proveedor. |
| "Bloquear" una conversación | **Tomar** (propiedad) / **aviso de colisión** (presencia) | Son dos niveles distintos (ADR-0030); "lock" sugiere un bloqueo que no existe. |
| "Canal" para un número o bot concreto | **Conexión de canal** | El canal es la familia (WhatsApp); la conexión es el número concreto. |
| "Inbox" para la deduplicación de eventos | **Inbox de eventos** | "Inbox" a secas es siempre la bandeja de atención. |
| "Cerrada" | **Resuelta** (`resolved`) | Un solo nombre para el estado final. |
