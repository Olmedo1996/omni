# Chatwoot · modelo de datos (referencia para omni)

> Referencia: Chatwoot **v4.20.3**, `db/schema.rb` versión `2026_11_25_100456` (115 tablas).
> Fuente leída: `db/schema.rb`, `app/models/`, algunos servicios y builders. **No** se leyó `enterprise/`.
> Regla: describimos comportamiento y estructura con nuestras palabras; no copiamos código, SQL ni nombres internos al diseño de omni.
> Todas las rutas son relativas a la raíz de Chatwoot y llevan el tag `@v4.20.3`.

## 0. Resumen

Chatwoot es un modelo **multi-tenant por columna** (`account_id`) con IDs enteros secuenciales, muchas columnas `jsonb` de "atributos adicionales" y casi **ninguna clave foránea**: de 115 tablas solo hay 20 `add_foreign_key`, y ninguna en el núcleo (cuentas, inboxes, contactos, conversaciones, mensajes). La integridad referencial, el borrado en cascada (`destroy_async`), la deduplicación de mensajes y la regla "una conversación abierta por contacto" viven en Ruby y Redis, no en PostgreSQL. Esa es la diferencia principal que omni corrige.

## 1. Flujo observable (cómo se recorren las tablas)

1. Un admin crea una **cuenta** (tenant) → un trigger crea una secuencia por cuenta para numerar conversaciones (`db/schema.rb:1910-1922`).
2. Invita **usuarios**; la pertenencia y el rol (agente/admin) viven en la tabla puente cuenta-usuario (`db/schema.rb:45-64`).
3. Conecta un **canal** (una tabla por proveedor: `channel_whatsapp`, `channel_telegram`, `channel_web_widgets`, `channel_email`…) y lo envuelve en un **inbox** mediante una relación polimórfica `channel_type` + `channel_id` (`db/schema.rb:1407-1433`).
4. Llega un mensaje → se resuelve el **contacto** y su identidad en ese inbox (**contact_inbox**, con `source_id` = id del cliente en el proveedor) (`db/schema.rb:829-843`).
5. Se busca una **conversación** no resuelta de ese contacto en el inbox o se crea una (`app/services/whatsapp/incoming_message_base_service.rb:119-127`).
6. Se inserta el **mensaje** (+ **attachments**) y se actualiza la actividad de la conversación (`app/models/message.rb:147`, `:505-507`).
7. Callbacks `after_commit` disparan eventos → webhooks, notificaciones, reporting_events, automatizaciones (`app/models/message.rb:148-151`, `app/models/conversation.rb:148-152`).

## 2. Modelo de datos por módulo de omni

Agrupado según los módulos de `docs/DOMAIN_MODEL.md`. Solo campos relevantes, descritos.

### 2.1 tenancy / identity
| Tabla | Qué guarda | Restricciones clave |
|---|---|---|
| `accounts` (`:66-82`) | Tenant: nombre, locale, feature flags como **bitmask** (`feature_flags`, `feature_flags_ext_1`), límites y ajustes en `jsonb`, `auto_resolve_duration`, estado activo/suspendido | Solo índice por `status`. Id `serial` (int32) |
| `users` (`:1820-1859`) | Usuario **global** (no por cuenta): credenciales Devise, tokens, OTP/2FA, `pubsub_token` para tiempo real, disponibilidad, firma | Único `(uid, provider)`; **`email` no es único** en BD (`:1853`) |
| `account_users` (`:45-64`) | Pertenencia usuario↔cuenta: rol (agent/admin), rol custom, disponibilidad por cuenta, política de capacidad, acepta conversaciones/llamadas | Único `(account_id, user_id)` (`:59`) |
| `access_tokens` (`:21-29`) | Token API polimórfico (usuario o bot) | Token único, guardado en claro |
| `user_sessions`, `account_saml_settings`, `custom_roles` | Sesiones por dispositivo, SSO SAML, roles con lista de permisos (`text[]`) | — |

### 2.2 inboxes / channels
| Tabla | Qué guarda | Restricciones clave |
|---|---|---|
| `inboxes` (`:1407-1433`) | Bandeja visible para agentes: nombre, `channel_type`+`channel_id` (polimórfico), auto-asignación, saludo, horario, zona horaria, CSAT, `lock_to_single_conversation`, `allow_messages_after_resolved` | Índice no único `(channel_id, channel_type)`: **nada impide dos inboxes sobre el mismo canal** |
| `channel_*` (`:629-812`) | Una tabla por proveedor con sus credenciales (tokens, secretos IMAP/SMTP, `provider_config jsonb`) | Unicidad **global** (no por cuenta) del identificador externo: `channel_whatsapp.phone_number` (`:810`), `channel_telegram.bot_token` (`:727`), `channel_email.email` (`:669`), `website_token` (`:793`) |
| `inbox_members` (`:1398-1404`) | Qué agentes ven un inbox | Único `(inbox_id, user_id)`; **sin `account_id`** |
| `working_hours`, `agent_bot_inboxes`, `inbox_assignment_policies`, `webhooks`, `integrations_hooks` | Configuración colgada del inbox | `agent_bot_inboxes` sin índices ni unicidad (`:121-128`) |

### 2.3 contacts
| Tabla | Qué guarda | Restricciones clave |
|---|---|---|
| `contacts` (`:845-876`) | Persona del cliente por cuenta: nombre(s), email, teléfono, `identifier` externo, tipo (visitor/lead/customer), bloqueado, empresa, `additional_attributes`/`custom_attributes` jsonb | Único `(email, account_id)` y `(identifier, account_id)` (`:871-872`), **pero sensible a mayúsculas**: el índice `lower(email)` no es único (`:863`); el modelo valida case-insensitive solo en Ruby (`app/models/contact.rb:51`). **Teléfono no único** (`:874`) |
| `contact_inboxes` (`:829-843`) | Identidad del contacto en un inbox: `source_id` (wa_id, chat_id de Telegram, email…), `hmac_verified`, `pubsub_token` del widget | Único `(inbox_id, source_id)` (`:839`) ✔. **Sin `account_id`**; `(contact_id, inbox_id)` no es único |
| `companies`, `notes` | Empresa del contacto (dominio único por cuenta si existe), notas internas | — |

### 2.4 conversations
`conversations` (`:1033-1085`):
- Claves: `id serial` interno, `display_id` por cuenta (asignado por **trigger** + secuencia por cuenta, único `(account_id, display_id)` `:1063`), `uuid` único global (`:1083`).
- Relaciones: `inbox_id`, `contact_id`, `contact_inbox_id`, `assignee_id` (usuario), `assignee_agent_bot_id`, `team_id`, `campaign_id`, `sla_policy_id`.
- Estado: `status` int (open/resolved/pending/snoozed, `app/models/conversation.rb:92`), `priority` (low…urgent, `:93`), `snoozed_until`, `status_changed_at`, `waiting_since`, `first_reply_created_at`.
- Actividad y lectura: `last_activity_at`, `last_message_at`, `contact_last_seen_at`, `agent_last_seen_at`, `assignee_last_seen_at`.
- Etiquetas desnormalizadas en `cached_label_list` (texto separado por comas, `:1058`).
- **No hay** columna `version` ni índice único parcial que garantice "una conversación abierta por contact_inbox".

Tablas satélite: `conversation_participants` (único usuario+conversación), `mentions` (único usuario+conversación), `applied_slas`/`sla_events`, `csat_survey_responses` (único por mensaje `:1200`), `conversation_outcomes`.

### 2.5 messaging
`messages` (`:1513-1546`):
- `content` texto (hasta 150 000 caracteres validado en Ruby, `app/models/message.rb:81`), `processed_message_content`, `content_type` (texto, input_select, cards, form…), `content_attributes` **json** (no jsonb), `additional_attributes`, `external_source_ids`, `sentiment`.
- `message_type` incoming/outgoing/activity/template (`app/models/message.rb:89`), `private` (nota interna), `status` sent/delivered/read/failed (`:105`).
- Remitente polimórfico `sender_type`+`sender_id` (User, Contact, AgentBot…).
- `source_id` = id del mensaje en el proveedor: **índice NO único y global** (`:1545`).
- Orden: índice `(conversation_id, account_id, created_at desc)` (`:1538`) y `default_scope` por `created_at` (`app/models/message.rb:135`). **No hay secuencia por conversación.**
- Búsqueda: índice GIN trigram sobre `content` (`:1537`).

`attachments` (`:253-267`): tipo, URL externa, coordenadas, `meta`; el fichero real va en ActiveStorage (`active_storage_*`).

### 2.6 teams / assignments
`teams` (nombre único por cuenta), `team_members` (único equipo+usuario, sin `account_id`), `assignment_policies` (orden, ventana de reparto justo), `agent_capacity_policies` + `inbox_capacity_limits` (límite de conversaciones por inbox), `leaves` (ausencias). Las asignaciones recientes por agente se cuentan en **Redis** (`lib/redis/redis_keys.rb` sección "Auto Assignment Keys").

### 2.7 labels
`labels` (`:1458-1468`): título único por cuenta (`:1467`), color, visibilidad. La relación conversación/contacto↔etiqueta usa la gema de tagging: `tags` es **global para todas las cuentas** (nombre único global `:1774`) y `taggings` es polimórfica sin `account_id` (`:1751-1768`). Renombrar o borrar una etiqueta se propaga con un job que reescribe taggings y `cached_label_list` (`app/models/label.rb:30,54-57`, `app/services/labels/destroy_service.rb:32-38`).

### 2.8 automation / macros / canned
`automation_rules` (evento, condiciones y acciones en jsonb, retraso opcional), `automation_rule_pending_executions` (ejecuciones diferidas, **único `(regla, conversación, episode_key)`** `:307` ✔), `macros` (acciones jsonb), `canned_responses` (atajo + contenido, sin unicidad del atajo), `custom_attribute_definitions` (clave única por modelo y cuenta), `custom_filters`.

### 2.9 notifications / webhooks / integrations
`notifications` (actor primario/secundario polimórficos, leído/pospuesto), `notification_settings` (flags bitmask, único cuenta+usuario), `notification_subscriptions` (push), `webhooks` (URL única por cuenta, lista de eventos jsonb, secreto), `integrations_hooks` (sin índices).

### 2.10 analytics / audit
`reporting_events` (evento con nombre libre + valor float, tiempos inicio/fin, sin unicidad → reintentos pueden duplicar métricas), `reporting_events_rollups` (agregados diarios, **único por cuenta/fecha/dimensión/métrica** `:1701` ✔), `audits` (gema de auditoría, polimórfica, sin `account_id`).

### 2.11 Fuera de alcance de omni (por ahora)
Captain/Copilot/conversation_monitor (IA), portales/artículos (help center), campañas, llamadas, Shopify, importaciones/exportaciones, `installation_configs`, `platform_apps`. Se listan en `db/schema.rb` pero no se estudiaron.

## 3. Garantías y fallos

### Hechos verificados (ruta:línea @ v4.20.3)
| # | Qué | Protegido por BD | Riesgo |
|---|---|---|---|
| F1 | Solo 20 FKs en todo el esquema, ninguna en accounts/inboxes/contacts/conversations/messages (`db/schema.rb:1890-1909`) | ✘ | Filas huérfanas; borrados en cascada asíncronos (`destroy_async`, p. ej. `app/models/account.rb:66-111`, `app/models/conversation.rb:133-140`) que pueden quedar a medias |
| F2 | `messages.source_id` sin unicidad (`db/schema.rb:1545`); la deduplicación de WhatsApp usa `find_by` + Redis `SET NX EX` con TTL 1 día (`app/services/whatsapp/incoming_message_base_service.rb:38-39`, `app/services/whatsapp/message_dedup_lock.rb:1-17`) | ✘ | Si Redis se vacía o el TTL vence, un reenvío del proveedor duplica el mensaje. Además el `find_by(source_id:)` **no filtra por cuenta ni inbox** (`app/services/whatsapp/incoming_message_service_helpers.rb:98-101`) |
| F3 | Otros canales serializan con mutex Redis por remitente (Facebook, Instagram, TikTok, email, WhatsApp) (`lib/redis/redis_keys.rb:83-93`); el comentario reconoce que el unlock no comprueba propietario (`app/jobs/mutex_application_job.rb:25-29`) | ✘ | Si un job supera el TTL, otro entra en paralelo y puede crear conversación duplicada |
| F4 | "Una conversación abierta" = buscar la última no resuelta y si no hay, `create!` (`app/services/whatsapp/incoming_message_base_service.rb:119-127`; `app/builders/conversation_builder.rb:10-17`) | ✘ (sin índice único parcial) | Carrera clásica find-or-create → dos conversaciones abiertas (caso A de `docs/plan/02`) |
| F5 | `contact_inboxes` sí tiene único `(inbox_id, source_id)` y el builder captura `RecordNotUnique` (`db/schema.rb:839`; `app/builders/contact_inbox_builder.rb:61-70`) | ✔ | Es el único find-or-create del flujo de entrada respaldado por constraint |
| F6 | Orden de mensajes por `created_at` (`app/models/message.rb:135`, `db/schema.rb:1538`) | ✘ | Empates y relojes distintos entre procesos desordenan el hilo (caso C) |
| F7 | Sin columna `version` en conversaciones ni mensajes (`db/schema.rb:1033-1062`, `:1513-1531`) | ✘ | Última escritura gana en cambios concurrentes de UI (caso E) |
| F8 | Email de contacto: único sensible a mayúsculas en BD; insensible solo en Ruby (`db/schema.rb:863,871`; `app/models/contact.rb:51`). Teléfono sin unicidad (`db/schema.rb:874`) | parcial | Contactos duplicados por carrera o por mayúsculas; el mismo teléfono puede existir en varios contactos |
| F9 | Tablas de negocio sin `account_id`: `contact_inboxes`, `inbox_members`, `team_members`, `taggings`, `tags`, `audits` (`db/schema.rb:829-843`, `:1398-1404`, `:1777-1785`, `:1751-1775`) | ✘ | El aislamiento depende de hacer siempre el join correcto; imposible aplicar RLS directa |
| F10 | Etiquetas: `tags` global entre cuentas y `cached_label_list` desnormalizado que se resincroniza por job (`db/schema.rb:1770-1775`, `:1058`; `app/services/labels/destroy_service.rb:32-38`) | ✘ | Nombres de etiqueta compartidos entre tenants; caché inconsistente entre el cambio y el job |
| F11 | Unicidad **global** de identificadores de canal (`phone_number` WhatsApp, `bot_token` Telegram, email) (`db/schema.rb:810,727,669`) | ✔ global | Correcto para evitar que dos tenants capturen el mismo número, pero el mismo número no puede reconectarse en otra cuenta sin borrar el primero |
| F12 | Secretos de canal en texto plano en columnas (`imap_password`, `smtp_password`, `bot_token`, `page_access_token`, `access_tokens.token`) (`db/schema.rb:653,660,724,676,24`) | — | Una fuga de BD expone credenciales de proveedores |
| F13 | `display_id` por cuenta vía trigger + **una secuencia PostgreSQL por cuenta** (`db/schema.rb:1910-1922`) | ✔ | Funciona, pero crea un objeto de BD por tenant (miles de secuencias en SaaS) |
| F14 | Antiflood: cuenta mensajes del último minuto en validación (`app/models/message.rb:344-352`) | ✘ | Consulta extra por inserción; no es atómica |
| F15 | Efectos secundarios en callbacks de modelo (`after_create_commit`, `after_update_commit`) para eventos, webhooks y reindexado (`app/models/message.rb:147-151`, `app/models/conversation.rb:142-152`) | ✘ | Si el proceso muere tras el commit y antes del callback, el evento se pierde (no hay outbox) |
| F16 | Buenas ideas que sí usan constraints: `automation_rule_pending_executions` único por episodio (`:307`), rollups únicos (`:1701`), `conversation_outcomes` con únicos parciales `WHERE ended_at IS NULL` (`:1014`), destinatarios de campaña con `source_id` único parcial (`:385`) | ✔ | Muestran que Chatwoot va migrando hacia garantías en BD en las partes nuevas |

### Suposiciones (no verificadas en esta lectura)
- S1. Los demás canales (Telegram, widget) tienen el mismo patrón find-or-create de conversación que WhatsApp; solo se leyó WhatsApp y el builder genérico.
- S2. `destroy_async` puede dejar datos parciales si el job falla; no se revisó la política de reintentos de ActiveJob.
- S3. El volumen de secuencias por cuenta (F13) no se midió como problema real; es inferencia.

## 4. Qué haremos distinto en omni

| Chatwoot | omni | Cubierto por |
|---|---|---|
| IDs `serial` + `uuid` + `display_id` | UUIDv7 como PK; número visible por tenant con contador en fila (`UPDATE … RETURNING`), sin secuencia por tenant | ADR-0018; spec de conversaciones (pendiente) |
| Casi sin FKs, cascada en Ruby | FKs en todas las relaciones de negocio, compuestas con `tenant_id` donde aplique; borrado de tenant como job explícito | ADR-0005, ADR-0006 |
| Tablas puente sin `account_id` | `tenant_id` en **todas** las tablas de negocio, incluidas puentes; RLS | ADR-0006, `docs/MULTITENANCY_SECURITY.md` |
| Dedup por Redis `SET NX` + `find_by` global | Tabla inbox de eventos con único `(tenant_id, channel_id, provider_message_id)` + `ON CONFLICT DO NOTHING`; único también en mensajes | ADR-0008, `docs/plan/02` §1 |
| Mutex Redis por remitente | `INSERT … ON CONFLICT` + `SELECT … FOR UPDATE` en contact_inbox; nada de locks en Valkey para corrección | CLAUDE.md, `docs/plan/02` §2 |
| "Última no resuelta" o crear | Índice único parcial: una conversación activa por `(tenant, contact_inbox)` `WHERE status <> 'resolved'` | ADR-0029 |
| Orden por `created_at` | `seq` por conversación asignado en la transacción, único `(conversation_id, seq)` | ADR-0021 |
| Sin `version` | Columna `version` + ETag/If-Match | ADR-0022 |
| Email único sensible a mayúsculas, teléfono libre | Columnas normalizadas (`email_normalized`, teléfono E.164) con únicos parciales por tenant | spec de contactos (pendiente) |
| `tags` global + caché en texto | Etiquetas por tenant con tabla puente `(tenant_id, conversation_id, label_id)`; nombres por FK, sin caché textual | spec de etiquetas (pendiente) |
| Secretos en claro | Cifrado de credenciales de canal (envelope) y tokens API hasheados | `docs/MULTITENANCY_SECURITY.md`; ADR nueva si se añade KMS |
| Callbacks `after_commit` | Outbox con River `InsertTx` en la misma transacción | ADR-0008, ADR-0016 |
| Feature flags bitmask | Tabla/jsonb de features por tenant, legible | spec de tenancy (pendiente) |
| Canal polimórfico `channel_type`+`channel_id` | `channel_connections` con `provider` + config cifrada; adaptadores por proveedor | ADR-0007 |

## 5. Preguntas abiertas
1. **Unicidad del número de WhatsApp**: ¿global (como Chatwoot) o por tenant? Global evita que dos clientes del SaaS registren el mismo número; en self-hosted da igual. Propuesta: único global entre conexiones **activas**.
2. **Usuarios globales o por tenant**: Chatwoot tiene `users` global + pertenencia por cuenta. ¿Lo mantenemos (un agente en varias empresas) o empezamos con usuario por tenant? Afecta a ADR-0031.
3. **Número visible de conversación**: ¿lo necesitamos en el MVP o basta con el UUID corto?
4. **Atributos personalizados**: ¿jsonb libre como Chatwoot o definiciones tipadas desde el inicio?
5. **Borrado**: ¿soft delete (retención/auditoría) o borrado real con job? Chatwoot borra en real de forma asíncrona.

## 6. Próximos pasos sugeridos
- Usar §2 y §4 como entrada de la primera spec de datos (`/spec` de tenancy + contactos + conversaciones + mensajes).
- Ampliar este documento con el flujo de Telegram cuando se estudie ese canal (verificar S1).
