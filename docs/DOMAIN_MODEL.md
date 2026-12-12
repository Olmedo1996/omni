# Modelo de dominio de omni

> **Nivel:** entidades, relaciones e invariantes. **No** fija columnas, tipos ni índices definitivos: eso lo hace la spec de cada módulo (con `/db-migration`). Donde se nombra una propiedad (`tenant_id`, `version`, `seq`…) es porque una ADR Accepted ya la decidió.
> **Fuentes:** ADR Accepted ([índice](adr/README.md)), [02 Problemas de Chatwoot y soluciones](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md), [MESSAGING_AND_CHANNELS](MESSAGING_AND_CHANNELS.md), [MULTITENANCY_SECURITY](MULTITENANCY_SECURITY.md), [chatwoot-data-model.md](research/chatwoot-data-model.md) (Chatwoot v4.20.3), [chatwoot-features.md](research/chatwoot-features.md), [GLOSSARY.md](GLOSSARY.md) y [JOURNEYS.md](JOURNEYS.md). Revisado el 2026-12-05.
> **Leyenda:** **✚** marca una mejora respecto a Chatwoot. Las referencias **CW-Fn** apuntan a la tabla de fallos verificados de [chatwoot-data-model.md §3](research/chatwoot-data-model.md#3-garantías-y-fallos) y las **CW-§x** a sus secciones.

## 1. Mapa de módulos

| Grupo | Módulos |
|---|---|
| Núcleo de atención | `identity`, `tenancy`, `contacts`, `teams`, `inboxes`, `conversations`, `messaging`, `assignments` |
| Integraciones y automatización | `channels`, `integrations`, `automation`, `notifications`, `webhooks` |
| Plataforma SaaS | `billing`, `audit`, `analytics`, `ai` |

Es un mapa de capacidades dentro de un monolito modular (ADR-0003), no una lista de servicios. Un módulo solo importa el paquete raíz de otro (`docs/plan/04_ESTRUCTURA_REPO_MODULAR.md`).

## 2. Responsabilidades

| Módulo | Es dueño de | No es dueño de |
|---|---|---|
| identity | Usuarios, métodos de autenticación, sesiones | Datos de negocio del tenant |
| tenancy | Tenants, membresías, roles, ajustes y features del tenant, invitaciones | Ciclo de vida de mensajes |
| contacts | Contactos, identidades de contacto, atributos, fusiones | Estado de la conversación |
| teams | Equipos y sus miembros | Ejecución de la política de asignación |
| inboxes | Inboxes, sus miembros, horario y políticas (respuesta, reapertura) | Protocolo del proveedor |
| channels | Adaptadores de proveedor, normalización, capacidades, recibos de webhook | Reglas de negocio de la conversación |
| integrations | Conexiones de canal: credenciales cifradas, OAuth, salud | Dominio de mensajes |
| conversations | Conversación: estado, prioridad, dueño, participantes, etiquetas aplicadas, secuencia | Detalles HTTP del proveedor |
| messaging | Mensajes, adjuntos (metadatos), estados de entrega, envíos salientes | Decisiones de asignación |
| assignments | Políticas, disponibilidad, carga, cola de espera, decisiones de asignación | Payloads del proveedor |
| automation | Reglas, versiones, ejecuciones, macros | Ejecución de código arbitrario |
| notifications | Notificaciones y preferencias | Fuente de verdad de la conversación |
| webhooks | Suscripciones salientes y entregas (F5) | Webhooks entrantes de proveedores (`channels`) |
| billing | Planes, suscripciones, uso, entitlements | Implementación de autorización |
| audit | Registro de auditoría de seguridad y negocio | Logging general |
| analytics | Modelos de lectura para reportes | Fuente de verdad transaccional |
| ai | Fuentes de conocimiento, fragmentos, embeddings, ejecuciones de IA | Datos canónicos de la conversación |

> Cambio respecto a la versión anterior: la disponibilidad del agente pasa de `teams` a `assignments`, porque es un dato de la política de asignación (carga, presencia consolidada) y en Chatwoot su reparto entre tablas y Redis es la causa de varios fallos ([02 §4](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#4-enrutamiento-y-asignación-automática)). `teams` conserva quién pertenece a qué equipo.

## 3. Entidades y relaciones

### 3.1 Diagrama del núcleo (MVP, fases 1–4)

Todas las entidades de negocio pertenecen a un `Tenant`; esas relaciones se omiten en el diagrama para que se lea.

```mermaid
erDiagram
    User ||--o{ AuthIdentity : "se autentica con"
    User ||--o{ Session : abre
    User ||--o{ Membership : tiene
    Tenant ||--o{ Membership : agrupa
    Tenant ||--o{ TenantAuthProvider : configura
    Membership }o--o{ Team : "es miembro de"
    Membership }o--o{ Inbox : "tiene acceso a"

    ChannelConnection ||--|| Inbox : alimenta
    ChannelConnection ||--o{ WebhookReceipt : recibe
    ChannelConnection ||--o{ ContactIdentity : "identifica en"
    Contact ||--o{ ContactIdentity : tiene
    Contact ||--o{ ContactMerge : "absorbe a"

    Inbox ||--o{ Conversation : contiene
    Contact ||--o{ Conversation : inicia
    ContactIdentity ||--o{ Conversation : "canal de respuesta"
    Conversation }o--o| Membership : "dueño (assignee)"
    Conversation }o--o| Team : "asignada a"
    Conversation ||--o{ ConversationParticipant : tiene
    Conversation }o--o{ Label : etiquetada
    Conversation ||--o{ Message : "ordena por seq"
    Conversation ||--o{ TimelineEvent : registra
    Message ||--o{ Attachment : adjunta
    Message ||--o{ DeliveryEvent : "cambia de estado"
    Message ||--o| OutboundRequest : "se envía con"

    Membership ||--o| AgentLoad : "carga y disponibilidad"
    Conversation ||--o{ AssignmentDecision : explica
    AutomationRule ||--o{ AutomationRuleVersion : versiona
    AutomationRuleVersion ||--o{ AutomationExecution : produce
    Conversation ||--o{ AutomationExecution : "afectada por"
```

### 3.2 Entidades por módulo

Columnas: **Relaciones** (cardinalidad), **Invariantes** (lo que la base de datos o el dominio garantizan) y **Mejora respecto a Chatwoot**.

#### identity
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **User** | Persona con identidad en la plataforma | 1–N AuthIdentity, Session, Membership | Email normalizado único (sin distinguir mayúsculas) | ✚ En Chatwoot `users.email` no es único en BD (CW-§2.1) |
| **AuthIdentity** | Método de login de un usuario: `local`, `oidc`, `saml`, `ldap` | N–1 User | Único por (proveedor, sujeto externo) | ✚ Separado del usuario desde el inicio (ADR-0031); Chatwoot mezcla Devise y SAML en `users` |
| **Session** | Sesión de servidor con cookie HttpOnly (`__Host-omni_session`) | N–1 User; empresa activa (`active_tenant_id`, spec 0004) | Revocable; en BD solo el SHA-256 del token; caduca a los 7 días sin uso o a los 30 desde el login; nunca token en `localStorage` | ✚ ADR-0020, spec 0003 |
| **AuthToken** | Enlace de un solo uso enviado por correo: confirmar email (24 h) o recuperar contraseña (1 h) | N–1 User | En BD solo el SHA-256; un uso (`used_at`); pedir uno nuevo invalida los anteriores del mismo propósito | ✚ spec 0003 |

#### tenancy
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **Tenant** | Organización cliente (empresa); frontera de aislamiento | 1–N de todo lo de negocio | Toda tabla de negocio lleva `tenant_id`; RLS activa (ADR-0006). La tabla `tenants` es global (como `users`); ajustes con `version` (spec 0004) | ✚ Chatwoot no tiene `account_id` en tablas puente (CW-F9) |
| **Membership** | Usuario dentro de un tenant con un rol (`admin`, `supervisor`, `agent`) | N–1 User, N–1 Tenant | Única por (tenant, usuario); siempre queda al menos un `admin` (bloqueo de la fila del tenant); RLS por tenant y lectura de las propias con `app.user_id` (ADR-0037) | ✚ Rol `supervisor` base (ADR-0030) |
| **Invitation** | Invitación de un email a un tenant con un rol | N–1 Tenant | Una abierta por (tenant, email); 7 días; un solo uso; en BD solo el SHA-256 del enlace, que cambia en cada envío (spec 0004) | ✚ Chatwoot crea un usuario sin confirmar |
| **Installation** | Fila única: si la instalación ya tiene su primera empresa | — | `/setup` solo con el código del log y mientras no exista ninguna empresa (spec 0004) | — |
| **TenantAuthProvider** | Configuración OIDC/SAML/LDAP del tenant | N–1 Tenant | Secretos cifrados | ✚ Por tenant (ADR-0031) |
| **TenantFeature** | Feature activada para el tenant | N–1 Tenant | Legible por nombre | ✚ Chatwoot usa bitmask (CW-§2.1) |

#### contacts
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **Contact** | Ficha del cliente final | 1–N ContactIdentity, Conversation | Email y teléfono **normalizados** (minúsculas, E.164) con unicidad parcial por tenant si existen; borrado lógico que conserva los datos (y su email/teléfono siguen ocupados), bloqueo con autor, fecha y motivo, y anonimización irreversible solo para administradores; `version` para concurrencia optimista | ✚ Chatwoot: email único sensible a mayúsculas y teléfono sin unicidad (CW-F8) |
| **ContactIdentity** | Identidad del contacto en una conexión (wa_id, chat_id, email, token de visitante) | N–1 Contact, N–1 ChannelConnection | Única por (tenant, conexión, id externo); find-or-create con `ON CONFLICT` | ✚ Equivale a `contact_inboxes`, pero ligada a la **conexión** y con `tenant_id` (CW-F5, CW-F9) |
| **ContactNote** | Nota interna de la ficha del contacto | N–1 Contact | Autor obligatorio; se borra de verdad; sin contenido en logs | ✚ Chatwoot: sin FK, autor opcional (spec 0007) |
| **ContactEvent** | Historial de cambios del contacto (solo nombres de campo) | N–1 Contact | Solo inserción; sobrevive a la anonimización | ✚ No existe en Chatwoot (spec 0007) |
| **ContactMerge** | Registro de una fusión manual | Contacto superviviente ← contacto absorbido | Auditable; nunca automática por nombre | ✚ Historial de fusión explícito (en Chatwoot no se estudió si deja rastro: suposición) |
| **ContactAttributeDefinition** | Atributo personalizado del tenant | N–1 Tenant | Clave única por tenant | Pregunta abierta: jsonb libre o tipado (§12) |

#### teams
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **Team** | Grupo de agentes | N–N Membership (TeamMember) | Nombre único por tenant | ✚ `TeamMember` con `tenant_id` (CW-F9) |

#### inboxes, channels e integrations
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **ChannelConnection** | Cuenta concreta con un proveedor (número, bot, widget, buzón) | 1–1 Inbox, 1–N WebhookReceipt, ContactIdentity | Credenciales cifradas (ADR-0040); `(provider, external_id)` único entre conexiones **activas** de toda la plataforma; estados `active`/`disconnected`; su fila nunca se borra; webhook por token opaco (spec 0008) | ✚ Una sola entidad con `provider` en lugar de una tabla por proveedor polimórfica; secretos cifrados (CW-F11, CW-F12, ADR-0007) |
| **Inbox** | Bandeja operativa para agentes | N–1 ChannelConnection (1–1 en MVP), N–N Membership, 1–N Conversation | Una conexión no alimenta dos inboxes | ✚ Chatwoot no impide dos inboxes sobre el mismo canal (CW-§2.2) |
| **InboxPolicy** | Ajustes del inbox: `reply_policy`, ventana de reapertura, horario, estrategia de asignación | 1–1 Inbox (son columnas de `inboxes`, no una tabla aparte; cada spec añade las suyas, spec 0008) | Valores de una lista cerrada | ✚ `reply_policy` y reapertura con ventana (ADR-0029, ADR-0030) |
| **WebhookReceipt** | Recibo durable de cada evento entrante | N–1 ChannelConnection | Único por (tenant, conexión, id de evento del proveedor); se guarda en la misma transacción que su efecto | ✚ Chatwoot deduplica con Redis `SET NX` y TTL (CW-F2, CW-F3) |

#### conversations
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **Conversation** | Unidad de atención | N–1 Inbox, Contact, ContactIdentity; 0..1 dueño y equipo; 1–N Message | **Una activa** por (inbox, contacto) con índice único parcial (ADR-0029); `last_seq` (ADR-0021); `version` (ADR-0022); transiciones solo por métodos de dominio | ✚ Chatwoot: find-or-create sin constraint, sin `version` (CW-F4, CW-F7) |
| **ConversationParticipant** | Agente que colabora sin ser dueño | N–1 Conversation, N–1 Membership | Único por (conversación, miembro) | — (Chatwoot ya lo tiene) |
| **Label** / **ConversationLabel** | Etiqueta del tenant y su aplicación | N–N Conversation (y Contact) | Nombre único por tenant; puente con `tenant_id` y FK | ✚ Chatwoot: `tags` global y caché en texto (CW-F10) |
| **TimelineEvent** | Hecho visible en la conversación (asignación, cambio de estado, regla ejecutada) | N–1 Conversation | Se escribe en la misma transacción que el cambio | ✚ Explica "por qué pasó" ([UX_PRINCIPLES](design/UX_PRINCIPLES.md) §2) |
| **ConversationNumber** | Número visible por tenant (si se adopta) | contador en la fila del tenant | `UPDATE … RETURNING`, sin secuencia por tenant | ✚ Chatwoot crea una secuencia PostgreSQL por cuenta (CW-F13). Pregunta abierta (§12) |

#### messaging
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **Message** | Entrante, saliente o nota interna | N–1 Conversation; remitente: contacto, miembro, regla o sistema | Único `(conversation, seq)`; id del proveedor único por conexión; `client_message_id` único por remitente | ✚ Chatwoot: orden por `created_at`, `source_id` no único y búsqueda global (CW-F2, CW-F6) |
| **Attachment** | Metadatos de un archivo en S3 genérico | N–1 Message | El archivo se sube fuera de la transacción | ADR-0032 |
| **DeliveryEvent** | Cambio de estado de entrega reportado por el proveedor | N–1 Message | Transiciones monótonas; estado `unknown` si no hay confirmación | ✚ Chatwoot no distingue "incierto" ni ordena estados ([chatwoot-features](research/chatwoot-features.md) F12) |
| **OutboundRequest** | Intención de envío al proveedor con su clave de idempotencia | 1–1 Message saliente | Se crea en la transacción; el envío lo hace un job | ✚ Sin red dentro de la transacción; reintentos sin duplicar ([MESSAGING_AND_CHANNELS](MESSAGING_AND_CHANNELS.md) §8) |

#### assignments
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **AgentLoad** | Disponibilidad consolidada, carga y capacidad del agente | 1–1 Membership | `open_count ≤ max_open` bajo `FOR UPDATE SKIP LOCKED`; reconciliado por job | ✚ Chatwoot guarda round robin y contadores en Redis (CW-§2.6) |
| **AssignmentPolicy** | Estrategia por inbox o equipo | N–1 Inbox/Team | Estrategia de una lista cerrada | — |
| **AssignmentDecision** | Por qué se eligió a un agente o por qué no se asignó | N–1 Conversation | Una por intento de asignación | ✚ No existe en Chatwoot |
| **TransferRequest** | Petición de traspaso de un agente | N–1 Conversation | Una pendiente por (conversación, solicitante) | ✚ ADR-0030 |

La **cola de espera** no es una entidad: son las conversaciones activas sin dueño, ordenadas por `unassigned_since` (o por prioridad/SLA).

#### automation
| Entidad | Qué es | Relaciones | Invariantes | Mejora respecto a Chatwoot |
|---|---|---|---|---|
| **AutomationRule** | Regla con prioridad, alcance y estado | 1–N AutomationRuleVersion | Prioridad explícita y única en su alcance | ✚ Chatwoot ejecuta sin orden definido ([chatwoot-issues](research/chatwoot-issues.md) §3) |
| **AutomationRuleVersion** | Versión inmutable de disparador + condiciones (AST tipado) + acciones (lista blanca) | N–1 AutomationRule | Validada con esquema al guardar | ✚ Versionado y `dry_run` ([02 §5](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#5-reglas-automáticas-automation)) |
| **AutomationExecution** | Ejecución de una versión por un evento | N–1 versión, N–1 Conversation | Única por (regla, evento disparador); guarda resultado o motivo de "no aplicó" | ✚ Idempotencia y log visible; Chatwoot solo lo tiene para ejecuciones diferidas (CW-F16) |
| **Macro** / **CannedResponse** | Acciones manuales / textos reutilizables | N–1 Tenant | Atajo único por tenant | ✚ Chatwoot no hace único el atajo (CW-§2.8) |
| **SlaPolicy** / **AppliedSla** | Objetivos de tiempo y su aplicación a una conversación | N–1 Tenant / N–1 Conversation | Una aplicada activa por conversación | Enterprise en Chatwoot; base en omni (F4) |

#### Transversales y después del MVP
| Entidad | Módulo | Qué es | Fase |
|---|---|---|---|
| **OutboxEvent** / jobs River | plataforma | Evento de dominio guardado con el cambio (`InsertTx`) | F1–F2 · ✚ Chatwoot usa callbacks `after_commit` (CW-F15) |
| **ConsumerInbox** | plataforma | Eventos ya procesados por cada consumidor | F2 · ADR-0008 |
| **Notification** / **NotificationPreference** | notifications | Aviso a un miembro y sus preferencias | F4 |
| **AuditRecord** | audit | Quién hizo qué, con `tenant_id` | F4–F5 · ✚ Chatwoot audita sin `account_id` (CW-F9) |
| **WebhookSubscription** / **WebhookDelivery** | webhooks | Webhooks salientes firmados y sus entregas | F5 |
| **Plan** / **Subscription** / **UsageRecord** | billing | Planes y consumo | F5 |
| **KnowledgeSource** / **Chunk** / **AiRun** | ai | Base de conocimiento y ejecuciones (humano en el bucle) | F6 · ADR-0012, ADR-0015 |
| Modelos de lectura | analytics | Agregados idempotentes por día y dimensión | F4 |

## 4. Identidad de contacto

No se asume que un teléfono, un email o un perfil social identifiquen a una persona de forma global.

- **Contact**: ficha del cliente dentro de un tenant.
- **ContactIdentity**: identidad externa acotada por proveedor y **conexión** (no por inbox). Si el tenant mueve un número de WhatsApp a otro inbox, las identidades siguen valiendo.
- **Vinculación**: explícita y auditable. Nunca fusión automática por nombre visible.
- **Duplicados**: la fusión es manual en el MVP y deja un `ContactMerge`; deshacer y detección asistida, después ([chatwoot-features](research/chatwoot-features.md) §6.8).
- **Mejora ✚**: en Chatwoot la identidad (`contact_inboxes`) cuelga del inbox y no lleva `account_id`; la unicidad de email depende de mayúsculas y la de teléfono no existe (CW-F5, CW-F8, CW-F9).

## 5. Canal, conexión e inbox

Tres conceptos separados:
- **Canal**: familia y capacidades (WhatsApp, Telegram, widget, email, simulador). En orden de implementación: WhatsApp → Telegram → widget → email (ADR-0028), tras el `simulator` (ADR-0025).
- **ChannelConnection**: la cuenta concreta autenticada (un número, un bot, un widget, un buzón), con credenciales cifradas y estado de salud.
- **Inbox**: el punto de entrada que ven los agentes y donde viven las políticas.

Permite varios números, bots, widgets o buzones por tenant, y cambiar la conexión de un inbox sin tocar las conversaciones.

**Mejora ✚**: Chatwoot usa una tabla por proveedor enlazada al inbox de forma polimórfica, guarda secretos en claro y no impide dos inboxes sobre el mismo canal (CW-§2.2, CW-F12). El webhook de Telegram lleva el token del bot en la URL ([chatwoot-features](research/chatwoot-features.md) F9); en omni la URL lleva un token opaco por conexión y se verifica `secret_token` o firma.

## 6. Ciclo de vida de la conversación

```mermaid
stateDiagram-v2
    [*] --> open: primer mensaje / creada por agente
    open --> pending: espera (bot, datos del cliente)
    pending --> open: responde cliente o agente
    open --> snoozed: posponer hasta fecha
    snoozed --> open: vence la fecha o escribe el cliente
    open --> resolved: resolver
    pending --> resolved: resolver
    snoozed --> resolved: resolver
    resolved --> open: reabrir (cliente escribe dentro de la ventana, o agente)
    resolved --> [*]: pasada la ventana, el siguiente mensaje crea otra
```

Invariantes:
- Tenant, inbox, contacto e identidad pertenecen al mismo tenant (FKs compuestas con `tenant_id`). ✚ Chatwoot no tiene FKs en el núcleo (CW-F1).
- **Una conversación activa** (`open`, `pending`, `snoozed`) por (inbox, contacto), con índice único parcial y find-or-create con `ON CONFLICT`. Los inboxes de email pueden desactivarlo (ADR-0029). ✚ (CW-F4)
- **Reapertura** si se resolvió hace menos de N días (7 por defecto, por inbox); si no, conversación nueva.
- Si llega un mensaje mientras se resuelve, gana el mensaje: la conversación queda `open` ([02 §2 caso B](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#2-race-conditions-al-crearactualizar-conversaciones)).
- El dueño debe ser un miembro elegible del inbox; "Tomar" es un `UPDATE` condicional (ADR-0030).
- Cambios concurrentes desde la UI con `version` + `If-Match` → `409` (ADR-0022). ✚ (CW-F7)
- Cada transición deja un `TimelineEvent` y un evento de dominio en el outbox.

## 7. Modelo de mensaje

Lo que un mensaje necesita expresar (no son columnas definitivas):
- Identidad interna (UUIDv7, ADR-0018), tenant y conversación.
- Posición `seq` en la conversación, asignada en la transacción (ADR-0021).
- Remitente: contacto, miembro, regla de automatización o sistema.
- Dirección: `incoming`, `outgoing`, `internal`.
- Tipo y contenido: texto o contenido estructurado **tipado por canal** (ubicación, tarjeta de contacto, plantilla, no soportado).
- Referencias a adjuntos.
- Id del proveedor (único por conexión) y `client_message_id` para envíos desde la UI.
- Tiempos: del proveedor, de recepción y de persistencia.
- Estado de entrega y metadatos seguros.

Los extras de cada proveedor van como extensiones tipadas o como registros validados del payload; nunca el payload completo sin validar como modelo de dominio. El estado de entrega es independiente del estado de la conversación: `pending → accepted → sent → delivered → read`, con `failed` y `unknown`, y transiciones monótonas.

**Mejora ✚**: Chatwoot ordena por `created_at`, su `source_id` no es único ni está acotado por cuenta, y deduplica con Redis (CW-F2, CW-F6).

## 8. Modelo de asignación

- Estrategias: `manual`, `round_robin`, `least_loaded`, `capacity`; después `skills` y `sticky`. Son una interfaz Go.
- La elegibilidad (miembro del inbox o equipo, `online`, con capacidad) y la carga viven en `AgentLoad`, en PostgreSQL. Valkey solo guarda presencia efímera y "escribiendo".
- La asignación corre en un job idempotente por conversación, encolado con `InsertTx` en la transacción que la provoca; también se dispara cuando un agente se conecta o libera capacidad (`drain_queue`).
- Sin agentes disponibles, la conversación queda en la cola de espera y se registra un `AssignmentDecision` con el motivo.
- **Mejora ✚**: en Chatwoot el round robin y los contadores viven en Redis, la asignación corre en callbacks del modelo y solo reacciona a cambios de la conversación (CW-§2.6, [chatwoot-features](research/chatwoot-features.md) F5–F7, [chatwoot-issues](research/chatwoot-issues.md) §2).

## 9. Modelo de automatización

- Regla = disparador + condiciones (AST tipado `all`/`any`) + acciones de una lista blanca, con prioridad, alcance (tenant, inbox, equipo), estado, versión y límites.
- Disparo por eventos del outbox; cada evento lleva `causation_id` y `automation_depth`. Profundidad máxima (p. ej. 3) y una regla no se dispara por eventos que ella causó.
- `AutomationExecution` única por (regla, evento): reintentar no repite acciones. Guarda también "no aplicó" con su motivo.
- `send_message` automático respeta la ventana de 24 h de WhatsApp y las plantillas.
- **Mejora ✚**: Chatwoot evalúa reglas sin orden, con SQL generada, falla en silencio y su único antibucle es ignorar eventos causados por una regla ([chatwoot-issues](research/chatwoot-issues.md) §3).

## 10. Eventos de dominio

Ejemplos (en pasado, en inglés):
`TenantCreated`, `MemberInvited`, `ContactCreated`, `ContactIdentityLinked`, `ContactsMerged`, `ChannelConnected`, `ChannelHealthChanged`, `WebhookReceived`, `ConversationCreated`, `ConversationReopened`, `ConversationStatusChanged`, `ConversationClaimed`, `ConversationAssigned`, `ConversationTransferred`, `MessageReceived`, `MessageCreated`, `MessageDeliveryUpdated`, `AgentAvailabilityChanged`, `AssignmentSkipped`, `AutomationExecuted`, `SLABreached`.

Cada evento lleva id, versión de esquema, fecha, tenant, agregado, actor y `causation_id`, y un snapshot inmutable de lo que los consumidores necesitan (para que webhooks y reglas no lean un estado posterior; [chatwoot-issues](research/chatwoot-issues.md) §5). Sin secretos ni datos personales innecesarios. Se guardan en el outbox en la misma transacción que el cambio (ADR-0008, ADR-0016). ✚ Chatwoot los emite desde callbacks `after_commit` y puede perderlos (CW-F15).

## 11. Invariantes transversales

| Invariante | Cómo se garantiza | Chatwoot |
|---|---|---|
| Ningún tenant ve datos de otro | `tenant_id` en toda tabla de negocio (incluidas las puente), FKs compuestas, RLS con `tx.WithTenant`, tenant tomado de la sesión o la conexión | Sin `account_id` en tablas puente (CW-F9) |
| Integridad referencial | FKs en todas las relaciones de negocio; borrado de tenant como job explícito | 20 FKs, ninguna en el núcleo (CW-F1) |
| Un evento del proveedor, un efecto | `WebhookReceipt` único + mensaje único por id del proveedor, en la misma transacción | Redis `SET NX` con TTL (CW-F2) |
| Una conversación activa por contacto e inbox | Índice único parcial + `ON CONFLICT` | Comprobación en Ruby (CW-F4) |
| Orden determinista | `seq` por conversación | `created_at` (CW-F6) |
| Sin escrituras perdidas | `version` + `If-Match` | Último gana (CW-F7) |
| Capacidad de agente respetada | `FOR UPDATE SKIP LOCKED` sobre `AgentLoad` | Redis, enterprise |
| Efectos al menos una vez sin duplicar | Outbox + consumidores idempotentes + `AutomationExecution` única | Callbacks (CW-F15) |
| Credenciales protegidas | Cifrado obligatorio; tokens API hasheados | En claro (CW-F12) |

## 12. Preguntas abiertas

Se resuelven en specs, no aquí:
1. **Número visible de conversación** (`ConversationNumber`) en el MVP o UUID corto.
2. **Atributos personalizados**: jsonb libre o definiciones tipadas.
3. **Borrado**: soft delete o borrado real con job; retención de mensajes y adjuntos.
4. **Reapertura con el dueño desconectado**: conservar, devolver a la cola o según presencia ([chatwoot-issues](research/chatwoot-issues.md) §6).
5. **Hilos de email**: qué cabeceras unen un correo a una conversación y cómo deduplicar IMAP.
6. **Ventana de 24 h y plantillas de WhatsApp**: si se modela como estado de la `ContactIdentity` o se calcula desde el último mensaje entrante.
7. **Definición exacta de "abierta" para la capacidad**: si `pending` y `snoozed` cuentan en `open_count`.

Resueltas en la [spec 0000](../specs/0000-mvp-scope/spec.md#14-clarificaciones) (2026-12-05): número de WhatsApp y bot de Telegram únicos entre conexiones activas de toda la plataforma; usuarios globales (`User` + `Membership`). Resueltas antes: varios agentes colaboran como participantes y el dueño es único (ADR-0030); reglas de propiedad y traspaso (ADR-0030); una conversación activa por contacto e inbox (ADR-0029).
