# Chatwoot · contactos, identidades, notas, bloqueo y borrado

> **Para qué sirve:** hechos de cómo Chatwoot resuelve los contactos, para que la [spec 0007](../../specs/0007-contacts/spec.md) decida qué copia y qué mejora. Son hechos del código, no decisiones de omni.
> **Fuente:** copia local de solo lectura, rama `develop`, v4.11.2-1416-gc9204f1e84 (`CHATWOOT_REF_DIR`). Las rutas son relativas a esa carpeta. Fecha: 2026-12-11.
> **Límite:** solo se leyó el código. No se revisaron issues de usuarios sobre contactos; lo que sigue no incluye quejas de foros.

## 1. Tablas y campos

| Tabla | Qué guarda | Restricciones reales en BD | Dónde |
|---|---|---|---|
| `contacts` | `name`, `middle_name`, `last_name`, `email`, `phone_number`, `identifier` (id externo del tenant), `contact_type` (visitor/lead/customer), `blocked`, `location`, `country_code`, `additional_attributes` y `custom_attributes` (jsonb), `last_activity_at`, `company_id` | Único `(email, account_id)` e `(identifier, account_id)`; el índice `lower(email)` **no** es único; el teléfono **no** tiene unicidad | `db/schema.rb:845-876` |
| `contact_inboxes` | Identidad del contacto **en un inbox**: `source_id` (wa_id, chat_id, email, uuid de visitante), `hmac_verified`, `pubsub_token` | Único `(inbox_id, source_id)`; **sin `account_id`**; `(contact_id, inbox_id)` no es único | `db/schema.rb:829-843` |
| `notes` | `content`, `contact_id`, `user_id` (opcional), `account_id` | Sin FK; `account_id` se rellena desde el contacto en un callback | `db/schema.rb:1559-1569`, `app/models/note.rb` |

## 2. Reglas que viven en Ruby y no en la base de datos

- **Email**: se pasa a minúsculas en `before_validation` (`app/models/contact.rb`, `prepare_email_attribute`) y se valida con la regex de Devise. Si llega vacío se guarda `NULL` para no chocar con el único.
- **Teléfono**: formato E.164 por regex (`\A\+[1-9]\d{1,14}\z`); la unicidad por cuenta se comprueba solo en el modelo, así que dos peticiones a la vez pueden crear dos contactos con el mismo número. Si el formato no vale, `discard_invalid_attrs` **vuelve al valor anterior en silencio**.
- **Identidad por canal**: `ContactInboxBuilder` genera el `source_id` según el canal (teléfono sin `+` para WhatsApp, email para email, uuid para widget y API). Si choca el único `(inbox_id, source_id)` porque el `source_id` ya pertenecía a **otro contacto** (pasa al editar el teléfono de un contacto o al fusionar), `update_old_contact_inbox` mueve la identidad al contacto actual y reintenta (`app/builders/contact_inbox_builder.rb:61-80`). Es decir: **la identidad se reasigna en silencio a otra persona**.
- **Fusión** (`app/actions/contact_merge_action.rb`): en una transacción mueve conversaciones, mensajes, `contact_inboxes`, notas y llamadas del contacto absorbido al superviviente y **borra** al absorbido. No deja un registro de la fusión. (La fusión es de la spec 0025; aquí solo importa que la 0007 deje el modelo preparado.)

## 3. Bloquear

- `blocked` es una columna del contacto (`contacts.blocked`). "Mute" en la UI = `resolved!` + `blocked: true` + mensaje de actividad (`app/models/concerns/conversation_mute_helpers.rb`). "Unmute" solo quita la marca.
- **WhatsApp**: si el contacto está bloqueado, el mensaje entrante se **descarta antes de crear nada**, salvo los ecos de mensajes que envía la propia empresa (`app/services/whatsapp/incoming_message_base_service.rb:43`). No queda ningún rastro.
- **Otras rutas**: una conversación que se crea para un contacto bloqueado nace `resolved` (`app/models/conversation.rb:328`) y no se notifica a los agentes (`app/builders/notification_builder.rb:29`). El bloqueo no se aplica igual en todos los canales: cada servicio de entrada decide por su cuenta.
- El bloqueo no tiene motivo, autor ni fecha.

## 4. Borrar

- `DELETE /contacts/:id` es un **borrado real** (`@contact.destroy!`) con `dependent: :destroy_async` sobre conversaciones, `contact_inboxes`, mensajes, notas y encuestas CSAT (`app/models/contact.rb`). Como el esquema casi no tiene FKs, el borrado en cascada son jobs que pueden quedar a medias.
- Se rechaza si el contacto está conectado ahora (`OnlineStatusTracker`) con un 422.
- Solo el `administrator` puede borrar (`app/policies/contact_policy.rb`). Cualquier agente puede crear y editar contactos.
- Se emite `CONTACT_DELETED` con un resumen serializado.
- No existe borrado lógico. Tampoco hay un flujo de "petición de supresión de datos"; el borrado real es lo único que hay.

## 5. Notas

- Una nota por fila, con autor opcional (`user_id` puede ser `NULL` si se borra al usuario). Ruta anidada bajo el contacto (`config/routes.rb:296`). Las notas se mueven al superviviente en la fusión.
- No hay un permiso propio de notas en la política de contacto: lo que puede ver el contacto lo ve cualquier agente.

## 6. Listado, búsqueda y panel

- Páginas de 15 (`RESULTS_PER_PAGE = 15`), paginación por **offset** y una variante `has_more` que pide 16 filas (`app/controllers/api/v1/accounts/contacts_controller.rb:14,149-162`).
- Búsqueda `ILIKE` sobre nombre, email, teléfono e identificador, con un índice GIN sobre las cuatro columnas (`db/schema.rb`, `index_contacts_on_name_email_phone_number_identifier`).
- Orden por última actividad con `NULLS LAST`, por nombre (con un `CASE` que manda los nombres que empiezan por número o símbolo al final), ciudad y país.
- "Contactos resueltos" = los que tienen email, teléfono o identificador (`Contact.resolved_contacts`). Los visitantes anónimos del widget se ven aparte.
- Existe un job para borrar visitantes viejos sin datos ni conversaciones (`scope :stale_without_conversations`).

## 7. Qué falla (para la tabla "Referencia Chatwoot y mejoras" de la spec)

| # | Hecho | Consecuencia | Ya recogido en |
|---|---|---|---|
| 1 | Email único sensible a mayúsculas en BD; teléfono sin unicidad | Duplicados por carrera o por formato | `chatwoot-data-model.md` F8 |
| 2 | `contact_inboxes` sin `account_id` | No se puede aplicar RLS directa | `chatwoot-data-model.md` F9 |
| 3 | La identidad cuelga del **inbox**, no de la conexión | Si el tenant cambia el número de inbox, hay que migrar identidades | `DOMAIN_MODEL.md` §4 |
| 4 | Reasignar un `source_id` a otro contacto en silencio | Una conversación puede aparecer en otra persona sin rastro | §2 de este documento |
| 5 | Bloqueo aplicado distinto por canal, sin motivo ni autor, sin rastro del descarte | Imposible saber cuántos mensajes se descartaron ni quién bloqueó | §3 |
| 6 | Borrado real en cascada asíncrona; sin FKs | Filas huérfanas si el job falla a medias; se pierde el historial de conversaciones | `chatwoot-data-model.md` F1 |
| 7 | Cualquier agente edita contactos; solo admin borra | Un agente puede cambiar el email de un contacto y mover su identidad | §2 y §4 |
| 8 | Paginación por offset y 15 por página | Lento y con saltos al haber miles de contactos | §6 |
