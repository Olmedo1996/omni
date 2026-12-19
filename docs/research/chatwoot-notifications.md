# Chatwoot: notificaciones a los agentes (comportamiento)

> Leído en Chatwoot v4.20.3 (solo comportamiento, nada de `enterprise/`, nada de código copiado). Fecha: 2026-12-19. Para la spec [0030](../../specs/0030-notifications/spec.md). Complementa [chatwoot-features.md](chatwoot-features.md) (N1 a N4).

## 1. Flujo observable

1. Pasa algo en una conversación: se crea, se asigna, entra un mensaje o alguien menciona a un agente en una nota.
2. Un listener decide a quién avisar (`app/listeners/notification_listener.rb:1-56 @v4.20.3`):
   - **Conversación creada** (o traspasada desde el bot): a **todos los miembros del inbox**, si la conversación no está pendiente (`:16-28`, `:2-14`).
   - **Asignada**: al nuevo asignado, solo si el cambio está marcado como «avisable» y la conversación no está pendiente (`:30-48`). Quien se asigna a sí mismo no se avisa por esa marca.
   - **Mensaje creado**: primero las menciones y después los mensajes nuevos (`:50-55`).
3. Mensaje nuevo (`app/services/messages/new_message_notification_service.rb:1-51 @v4.20.3`): solo mensajes entrantes o salientes, nunca notas (`app/models/concerns/message_filter_helpers.rb:16-18`). Avisa al asignado si no es quien escribió (`:15-27`) y a los participantes de la conversación menos el autor (`:29-44`). Antes de avisar mira si ya existe un aviso para esa persona y ese mensaje (`:48-50`), para no avisar dos veces a quien fue mencionado.
4. Menciones (`app/services/messages/mention_service.rb:1-74 @v4.20.3`): solo en notas privadas con texto (`:17-19`). Lee las menciones de usuario y de equipo del texto (un equipo se expande a sus miembros, `:21-38`), deja solo a admins y miembros del inbox (`:40-49`), suma a los mencionados como participantes (`:69-73`) y avisa a cada uno menos a quien escribe (`:51-66`).
5. Al crear el aviso (`app/builders/notification_builder.rb:1-54 @v4.20.3`):
   - «Conversación creada» solo se guarda si la persona la tiene activada por correo o push (`:14-23`, `:27`). Los demás tipos se guardan siempre.
   - Contacto bloqueado: sin aviso, salvo menciones (`:29`).
   - Comprueba que la persona pueda ver la conversación con la misma política que al abrirla (`:31`, `:42-53`).
6. Al guardarse (`app/models/notification.rb:52-55, 157-166 @v4.20.3`): encola el push si la persona lo tiene activado para ese tipo, el correo si lo tiene activado, y un job que **borra los avisos anteriores de la misma persona y conversación** (`app/jobs/notification/remove_duplicate_notification_job.rb:1-16`). Emite eventos de creado, actualizado y borrado al canal de la persona.
7. Al abrir la conversación, sus avisos se marcan leídos (`app/controllers/api/v1/accounts/conversations_controller.rb:113-118`, `app/services/notification/mark_conversation_read_service.rb:1-25`).

## 2. Centro de notificaciones

- API (`config/routes.rb:398-409 @v4.20.3`): listar, marcar leída, marcar no leída, posponer, borrar uno, borrar todos (o solo los leídos), marcar todo leído y contar no leídos.
- La lista (`app/finders/notification_finder.rb:1-80 @v4.20.3`): 15 por página (`:4`), ordenada por última actividad (`:14`). Por defecto oculta los leídos y los pospuestos (`:69-75`); se piden con `includes`.
- Al listar vuelve a filtrar por acceso: un agente ve avisos solo de conversaciones de sus inboxes o equipos; un admin, todos (`:31-63`).
- **Posponer** un aviso: lo oculta hasta una fecha. Un job lo vuelve a mostrar como no leído y guarda cuándo estaba pospuesto (`app/jobs/notification/reopen_snoozed_notifications_job.rb:1-31`), solo si la persona sigue teniendo acceso (`:26-30`).
- **Retención**: cada día borra los avisos de más de un mes y deja como mucho 300 por persona (`app/jobs/notification/remove_old_notification_job.rb:1-53`, `config/schedule.yml:83-87`).

## 3. Preferencias

- Una fila por persona y cuenta con dos máscaras de bits: tipos por correo y tipos por push (`app/models/notification_setting.rb:1-35 @v4.20.3`), única por cuenta y persona (`:15`).
- Al entrar a una cuenta, por defecto **solo la asignación**, por correo y por push (`app/models/account_user.rb:51-56 @v4.20.3`).
- El aviso dentro del panel no se puede apagar: las preferencias solo tocan correo y push.

## 4. Correo

- Se encola al crear el aviso, sin espera (`notification.rb:157-166`; el propio código deja la espera como idea pendiente en `:160-162`).
- No se manda si el aviso ya está leído, si el correo de la persona no está confirmado, si ya no lo tiene activado o si la cuenta pasó su límite de correos (`app/services/notification/email_notification_service.rb:14-24 @v4.20.3`).
- Asunto con el nombre del agente y el número de conversación (`app/mailers/agent_notifications/conversation_notifications_mailer.rb:2-31`); el cuerpo incluye el contenido del mensaje.

## 5. Push del navegador

- Suscripciones por persona, con endpoint y claves del navegador; identificador único (`app/models/notification_subscription.rb:1-40 @v4.20.3`). Solo acepta endpoints HTTPS de los servicios de push conocidos (Google, Mozilla, Microsoft, Apple, `:30-39`), lo que evita que se use para hacer peticiones a cualquier sitio.
- El push lleva título, una etiqueta y la URL de la conversación (`app/services/notification/push_notification_service.rb:33-43`), firmado con claves VAPID (`:45-63`). El título es el tipo y el número de conversación; el cuerpo del mensaje no viaja en el push del navegador.
- Una suscripción caducada o inválida se borra al fallar el envío (`:81-90`).
- También manda a apps móviles (FCM) y a través de un hub propio de Chatwoot (`:9-13`); fuera de alcance para Omni.

## 6. Sonido y pestaña

- En el perfil se elige cuándo sonar: nunca, mis conversaciones, sin asignar o todas; solo con la pestaña oculta o siempre; el tono; y repetir cada 30 segundos mientras haya conversaciones sin leer (`app/javascript/dashboard/helper/AudioAlerts/DashboardAudioNotificationHelper.js:22-160 @v4.20.3`). También cambia el favicon (`faviconHelper.js`).

## 7. Instalación (PWA)

- Publica un manifiesto con nombre, iconos y colores (`public/manifest.json @v4.20.3`) y un service worker de unas 40 líneas que solo recibe el push y abre la conversación al pulsarlo (`public/sw.js:3-37`). El panel lo registra al activar el push (`app/javascript/dashboard/helper/pushHelper.js:18`). No guarda nada para usar sin conexión.

## 8. Garantías y fallos

- **Duplicados por carrera**: «¿ya avisé a esta persona por este mensaje?» se mira y luego se crea (`new_message_notification_service.rb:48-50`), sin restricción única. Dos jobs a la vez pueden crear dos avisos.
- **Agrupar a posteriori**: deja un aviso por persona y conversación borrando los anteriores en otro job (`remove_duplicate_notification_job.rb:11-15`), ordenando por `created_at`. Entre medias hay duplicados visibles, y dos jobs a la vez pueden borrar el más nuevo. Los índices se llaman «uniq» pero no son únicos (`db/schema.rb:1597-1598`).
- **Efectos en callbacks**: el correo, el push y la limpieza salen de `after_create_commit` del modelo (`notification.rb:52-55`).
- **Correo sin espera**: si el agente está mirando la pantalla recibe igualmente el correo al instante, y un mensaje tras otro genera un correo por cada aviso.
- **«Conversación creada» a todo el inbox**: con inboxes grandes es mucho ruido; por eso está apagado por defecto.
- **Push a cualquier hora**: no tiene en cuenta si la persona tiene el panel abierto y a la vista.
- **Acceso perdido**: el aviso sigue guardado; se oculta al listar, pero el push y el correo ya salieron.

## 9. Qué haremos distinto en Omni

| Tema | Chatwoot | Omni (spec 0030) |
|---|---|---|
| Un aviso por persona y conversación | Se crean varios y un job borra los viejos | Restricción única `(tenant, persona, conversación)` y `ON CONFLICT DO UPDATE`: sin duplicados ni borrados |
| Avisar dos veces por el mismo mensaje | Comprobar y crear | El mismo `ON CONFLICT` guarda el último mensaje avisado; repetir el job no cambia nada |
| Efectos | Callbacks del modelo | Jobs River encolados con `InsertTx` en la transacción del cambio |
| Correo | Inmediato | Espera unos minutos y no sale si ya lo leyó o si el aviso se actualizó y ya hubo correo por esa conversación |
| Push | Siempre | El service worker no muestra el push si hay una ventana del panel enfocada |
| Acceso | Se comprueba al crear y al listar | Igual, y además antes de mandar el correo y el push |
| Posponer avisos | Sí | No: ya se puede posponer la conversación (ver P8) |
| Retención | 1 mes y 300 por persona | Igual, con un barrido diario |

## 10. Preguntas abiertas

Pasan a la spec 0030 §15.
