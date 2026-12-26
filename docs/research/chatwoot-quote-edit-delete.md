# Chatwoot: citar, editar y borrar mensajes (v4.21.0)

Solo comportamiento, leído de `app/` (sin `enterprise/`). Fecha: 26 de diciembre de 2026.

## Citar (responder a un mensaje)

- El mensaje guarda la cita en `content_attributes`: `in_reply_to` (id interno) e `in_reply_to_external_id` (id del proveedor). `Messages::InReplyToMessageBuilder` busca el citado en la misma conversación por id o por `source_id`.
- Entrante: Telegram trae `reply_to_message.message_id`; WhatsApp trae `context.id`; Instagram y Messenger traen `reply_to.mid`. Si el citado no está en la conversación, en un entrante se guarda solo el id externo.
- Saliente: el agente elige «Responder» sobre un mensaje y el envío pasa el id del proveedor: `context.message_id` en WhatsApp Cloud, `reply_to_message_id` en Telegram (también en archivos y grupos de medios).
- La interfaz muestra el citado encima del mensaje, recortado; tocarlo lleva al original.

## Editar

- El agente no puede editar un mensaje enviado: no hay endpoint de edición.
- Entrante: solo Telegram. `edited_message` (y `edited_business_message`) reemplaza el texto o el pie del mensaje guardado. No se guarda la versión anterior ni se marca como editado en la interfaz.

## Borrar

- `DELETE .../messages/:id` reemplaza el contenido por el texto «Este mensaje fue eliminado», marca `deleted: true` y borra los adjuntos. No se envía nada al canal: el cliente sigue viendo el mensaje.
- Entrante: Instagram manda `is_deleted` cuando el cliente anula el envío; Chatwoot marca el mensaje como borrado.

## Problemas que vemos

- Borrar en Chatwoot da una falsa idea: el mensaje sigue en el teléfono del cliente.
- La edición entrante pisa el texto sin rastro; un agente no sabe qué decía antes.
- No hay forma de corregir una errata en Telegram o en el chat web, que sí lo permiten.
- La cita saliente en archivos y la entrante fuera de la conversación quedan a medias.
