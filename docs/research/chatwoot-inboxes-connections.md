# Investigación: inboxes, miembros y conexiones de canal en Chatwoot

- **Referencia**: Chatwoot `v4.11.2-1416-gc9204f1e84` (rama develop, copia local de solo lectura). Las referencias `ruta:línea` son de esa copia. No se ha leído `enterprise/`.
- **Fecha de consulta**: 2026-12-11.
- **Para**: spec 0008 `inboxes-and-connections`.
- **Alcance**: solo comportamiento. Complementa [chatwoot-data-model.md](chatwoot-data-model.md) §2.2 y [chatwoot-features.md](chatwoot-features.md) (In1, In2, In5–In8, Ig1).
- **Convención**: **[H]** = hecho verificado con referencia; **[S]** = suposición o inferencia.
- **Método**: lectura directa del código en el hilo principal (el subagente `researcher` ya falló antes en este repo por un hook; ver memoria del proyecto). No se han buscado issues nuevos: los fallos conocidos de canales y tokens están en [chatwoot-issues.md](chatwoot-issues.md).

---

## 1. Modelo: un inbox envuelve un canal polimórfico

- [H] `inboxes` tiene `channel_type` + `channel_id` (referencia polimórfica) y `account_id` (`app/models/inbox.rb:1-30`, cabecera de esquema). Cada proveedor tiene su propia tabla `channel_*` con sus credenciales (`app/models/channel/telegram.rb`, `channel/whatsapp.rb`).
- [H] `belongs_to :channel, polymorphic: true, dependent: :destroy` (`inbox.rb:64`): borrar el inbox borra el canal, y no hay FK en la base de datos (ver F1 de chatwoot-data-model).
- [H] El inbox mezcla en una sola tabla identidad, ajustes de atención y de producto: saludo, horario laboral, CSAT, asignación automática (`enable_auto_assignment`, `auto_assignment_config`), `lock_to_single_conversation`, `allow_messages_after_resolved` (por defecto `true`), `sender_name_type` (`friendly`/`professional`) y `business_name` (`inbox.rb:1-30`, enum en `:84`).
- [H] Dos inboxes pueden apuntar al mismo canal: el índice `(channel_id, channel_type)` no es único (`db/schema.rb:1407-1433`; recogido en chatwoot-data-model §2.2).

## 2. Unicidad del identificador externo

- [H] WhatsApp: `validates :phone_number, presence: true, uniqueness: true` (`app/models/channel/whatsapp.rb:39`) y además índice único en la base. La unicidad es **global** (no por cuenta) y no distingue conexiones activas de otras: una vez creado, el número queda ocupado hasta que se borra el canal.
- [H] Telegram: `bot_token` único (`channel/telegram.rb:27`) y cifrado **determinista** (`encrypts :bot_token, deterministic: true`, `:21`) precisamente para poder buscar y exigir unicidad sobre el valor cifrado.
- [H] Telegram valida el token contra la API del proveedor antes de crear (`before_validation :ensure_valid_bot_token, on: :create`, `:26`) y registra el webhook al guardar (`before_save :setup_telegram_webhook`, `:28`): llamadas de red dentro del ciclo de guardado.
- [S] Como la unicidad se comprueba en la validación de Rails y en el índice, dos altas simultáneas del mismo número acaban en un error de base de datos que el usuario ve como un 500 o un mensaje genérico (no se ha probado).

## 3. Credenciales y token del webhook

- [H] El cifrado es **condicional**: `encrypts :bot_token … if Chatwoot.encryption_configured?` (`telegram.rb:21`) y `encrypts :business_management_token if Chatwoot.encryption_configured?` (`whatsapp.rb:31`). Sin la configuración de cifrado, los secretos quedan en claro (F10/F12 de chatwoot-data-model).
- [H] En el proveedor `default` de WhatsApp (360dialog) el token de la URL del webhook se asegura en `before_validation` (`whatsapp.rb:35-36`, `:164-172`): en una conexión nueva es aleatorio (`SecureRandom.hex(16)`) y en una existente sin token se **deriva** con HMAC del `secret_key_base` y el id del canal. Lo derivado de un secreto global no se puede rotar sin cambiar ese secreto. [S] Los otros proveedores no tienen ese token en la ruta (Telegram lleva el token del bot, chatwoot-features F9).

## 4. Quién ve y quién gestiona un inbox

- [H] Crear, editar y borrar un inbox: solo administradores (`app/policies/inbox_policy.rb`: `create?`, `update?`, `destroy?` → `administrator?`).
- [H] Ver un inbox: `show?` exige estar en `assigned_inboxes`; `Scope#resolve` devuelve `user.assigned_inboxes` (`inbox_policy.rb:1-30`).
- [H] `assigned_inboxes`: el administrador ve **todos** los inboxes de la cuenta; el agente solo los suyos vía `inbox_members` (`app/models/user.rb:164-166`).
- [H] `inbox_members`: único `(inbox_id, user_id)`, **sin `account_id`** (chatwoot-data-model F9). Al crear un miembro se añade al reparto round robin en Redis y al borrarlo se quita (`app/models/inbox_member.rb:25-26`): la membresía tiene un efecto secundario fuera de la base de datos.
- [H] `Inbox#add_members` / `remove_members` operan por lista (`inbox.rb:98`, `:106`).

## 5. Borrado

- [H] `DELETE` responde 200 de inmediato y encola `DeleteObjectJob` (`app/controllers/api/v1/accounts/inboxes_controller.rb:82-85`). El job borra conversaciones, identidades de contacto y mensajes en lotes de 5000 y después el inbox (`app/jobs/delete_object_job.rb:1-30`).
- [H] Es un borrado **real y asíncrono**: la respuesta no dice si terminó, y el historial desaparece. Al borrar el canal de WhatsApp se intenta limpiar los webhooks del proveedor (`whatsapp.rb:45`, `before_destroy :teardown_webhooks`).
- [S] Si el job falla a mitad, quedan conversaciones o mensajes huérfanos (no hay FKs que lo impidan).

## 6. «Permitir mensajes tras resolver» (In6) y una sola conversación (In5)

- [H] `allow_messages_after_resolved` solo se hace cumplir en el **widget**: el controlador de mensajes del widget responde 403 si la conversación está resuelta y la opción es `false` (`app/controllers/api/v1/widget/messages_controller.rb:49-56`). No hay otro uso en `app/` salvo serializarla (`app/presenters/inbox/event_data_presenter.rb`) y un importador. Los canales por webhook ignoran la opción.
- [H] `lock_to_single_conversation` decide si se reutiliza siempre la última conversación (ADR-0029 ya lo compara).
- [S] La opción de Chatwoot es binaria; no existe una ventana de días. La ventana (por defecto 7) es una mejora de omni (ADR-0029).

## 7. Qué se copia, qué se mejora (resumen)

| Tema | Chatwoot | Para omni |
|---|---|---|
| Canal | Una tabla por proveedor, polimórfica, sin FK | Una tabla `channel_connections` con `provider` y configuración cifrada |
| Unicidad del número o bot | Global, de por vida, comprobada en Rails; alta simultánea sin garantía de mensaje claro | Único entre conexiones **activas** de toda la plataforma, garantizado por un índice parcial; se libera al desconectar |
| Cifrado | Condicional a una configuración | Obligatorio; sin clave la aplicación no arranca en producción |
| Token del webhook | En 360dialog, aleatorio o derivado de un secreto global; en otros proveedores no existe | Aleatorio por conexión, con rotación posible; la empresa viaja dentro del token |
| Visibilidad | Admin ve todo; agente solo sus inboxes | Igual para el admin; supervisor y agente solo los suyos |
| Miembros | Sin `account_id`; efectos en Redis | Con `tenant_id` y FK compuestas; sin efectos fuera de PostgreSQL |
| Borrado | Real, asíncrono, destruye el historial | Archivar (borrado lógico), conserva datos, libera el número |
| Resolver y volver a escribir | Opción binaria, solo en el widget | Ventana de reapertura por inbox, aplicable a todos los canales (la usa la spec 0011) |

## 8. Preguntas que esta nota no resuelve

- Qué verifica cada proveedor al conectar (WhatsApp, Telegram, email): lo fija la spec de cada canal con la documentación oficial vigente (0018, 0019, 0022).
- Cuándo se rota la clave de cifrado y cómo se reencripta: spec 0017.
