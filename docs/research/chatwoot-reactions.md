# Reacciones: cómo lo hace Chatwoot (v4.21.0) y otras referencias

Fecha: 2026-12-24. Solo comportamiento; no se copió código.

## Chatwoot
- No guarda reacciones. El servicio de entrada de WhatsApp descarta los mensajes de tipo `reaction`, `ephemeral` y `request_welcome` sin crear nada (`app/services/whatsapp/incoming_message_service_helpers.rb` @v4.21.0, `unprocessable_message_type?`; el comentario de `incoming_message_base_service.rb` dice que no las soporta todavía).
- Instagram tampoco: el job de eventos solo atiende `message`, `read` y `postback`, y anota que las reacciones quedan para más adelante (`app/jobs/webhooks/instagram_events_job.rb` @v4.21.0).
- La integración con Slack ignora las reacciones a propósito (`lib/integrations/slack/incoming_message_builder.rb` @v4.21.0).
- El panel no ofrece reaccionar a un mensaje. Consecuencia para el agente: si el cliente responde con un pulgar en WhatsApp, el agente no ve nada y la conversación parece sin respuesta.

## libredesk (fork pdf3rn, AGPL; solo comportamiento)
- Una tabla de reacciones con una por persona por mensaje (la del contacto que llega de WhatsApp y la de la empresa que pone un agente).
- La reacción de la empresa es una sola por mensaje: si otro agente reacciona, reemplaza la anterior. Quitarla es mandar un emoji vacío.
- Seis reacciones rápidas en un menú junto al mensaje; muestra el emoji con un contador y, al pasar el cursor, quién reaccionó.
- Antes de enviar a WhatsApp revisa que la ventana de atención siga abierta.
- Una reacción de WhatsApp a un mensaje que no está guardado se ignora y se anota en el log de depuración.
- Valida que el texto sea un solo emoji (con tono de piel, secuencias unidas y banderas).

## Proveedores
- **WhatsApp Cloud API** ([mensajes de reacción](https://developers.facebook.com/documentation/business-messaging/whatsapp/messages/reaction-messages), [webhook](https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/reference/messages/reaction/)): se envía un mensaje `type: reaction` con `message_id` y `emoji`. No llega si el mensaje tiene más de 30 días, no existe, se borró o es otra reacción; el fallo vuelve como estado con el error `131009`. Cuando el cliente quita su reacción, el webhook llega sin el campo `emoji`.
- **Telegram Bot API** ([referencia](https://core.telegram.org/bots/api)): `setMessageReaction` pone las reacciones del bot en un mensaje (un bot normal, una sola, con un emoji de la lista que Telegram admite; lista vacía la quita). Para recibir las del usuario hay que pedir `message_reaction` en `allowed_updates`; la documentación dice que el bot debe ser administrador del chat, así que en chats privados no está garantizado que lleguen.
- **Correo**: no hay un estándar de reacciones que lean todos los clientes.

## Qué tomamos y qué mejoramos
- Tomamos de libredesk: una reacción por persona, una sola de la empresa por mensaje en los canales que la envían, reacciones rápidas y quitar con el mismo botón.
- Mejoramos sobre Chatwoot: el agente ve cuando el cliente reacciona, en todos los canales que lo informan.
- Mejoramos sobre libredesk: reacciones internas del equipo en notas y en canales sin reacciones; estado de envío con error visible si el proveedor la rechaza; el widget web también reacciona; la reacción nunca cuenta como respuesta del cliente.
