# Mensajes con opciones y flujos: Chatwoot y los proveedores

Fecha: 2026-12-27 · Para las specs 0062 (mensajes con opciones) y 0063 (constructor de flujos), punto 10 del plan 07.

## Chatwoot v4.21.0 (solo comportamiento, sin `enterprise/`)

- El tipo de mensaje `input_select` lleva `items` (título y valor). Solo lo crean bots y la API: el panel no tiene forma de escribirlo, solo lo muestra.
- WhatsApp Cloud: con hasta 3 opciones sin descripción manda botones de respuesta; con más, o con descripción, manda una lista con el botón «Choose an item» traducido. No recorta los títulos: un título de más de 20 caracteres hace que Meta rechace el envío.
- La respuesta del cliente (`button_reply`, `list_reply`, `button`) entra como texto con el título. El id de la opción se pierde; el propio código lo marca como pendiente («TODO: map interactive messages back»). Las respuestas de WhatsApp Flows (`nfm_reply`) se guardan como datos sueltos.
- Telegram: teclado en línea con una fila por opción y `callback_data` = valor. La pulsación entra como mensaje cuyo texto es el valor, no el título. Responde `answerCallbackQuery` en la respuesta del webhook.
- Facebook: respuestas rápidas (`quick_replies`) con las opciones. Instagram: no las manda.
- Widget: muestra las opciones como botones; al elegir guarda `submitted_values` en el mensaje y oculta los botones.
- Flujos: el código abierto no tiene constructor. Los bots son externos (bots de agente por webhook, Dialogflow); la conversación queda en «pendiente» mientras el bot atiende y pasa a «abierta» con el traspaso. Captain está en `enterprise/` y no se leyó.

Qué no copiar: opciones que solo crea un bot, títulos sin recortar que fallan en Meta, respuestas que pierden qué opción eligió el cliente, y la falta de respaldo en los canales sin botones.

## Lo que permiten los proveedores

WhatsApp Cloud API (mensajes de servicio, dentro de la ventana de 24 h):
- Botones de respuesta: hasta 3; título hasta 20 caracteres, id hasta 256; cuerpo hasta 1024; pie hasta 60. La pulsación llega como `interactive.button_reply {id, title}` con `context.id` del mensaje original.
- Lista: hasta 10 filas en total (hasta 10 secciones); título de fila hasta 24, descripción hasta 72, id hasta 200; texto del botón hasta 20; cuerpo hasta 4096; encabezado de texto y pie hasta 60. La elección llega como `interactive.list_reply {id, title, description}`.
- Fuentes: [botones de respuesta](https://developers.facebook.com/docs/whatsapp/cloud-api/messages/interactive-reply-buttons-messages/), [listas](https://developers.facebook.com/documentation/business-messaging/whatsapp/messages/interactive-list-messages.md).

Messenger:
- Respuestas rápidas: hasta 13; título hasta 20; `payload` hasta 1000. Al tocar, desaparecen y el título se publica como mensaje; el webhook trae `message.quick_reply.payload` y el texto. Desaparecen también con el siguiente mensaje. Fuente: [respuestas rápidas](https://developers.facebook.com/documentation/business-messaging/messenger-platform/send-messages/quick-replies).

Instagram:
- Respuestas rápidas: hasta 13, título hasta 20, solo texto; no se ven en la computadora. El webhook trae `quick_reply.payload`. Fuente: [respuestas rápidas de Instagram](https://developers.facebook.com/documentation/business-messaging/instagram-messaging/features/quick-replies.md).

Telegram Bot API:
- Teclado en línea: `callback_data` de 1 a 64 bytes. La pulsación llega como `callback_query {id, from, message, data}`; hay que llamar `answerCallbackQuery` o la app sigue mostrando que espera. El webhook debe pedir `callback_query` en `allowed_updates`. Fuente: [Bot API](https://core.telegram.org/bots/api).

## Qué toma omni

- Un solo tipo, «mensaje con opciones», que escriben las personas desde el compositor, las respuestas guardadas y las reglas automáticas, y que después usarán los flujos.
- omni valida los límites antes de enviar y elige la forma por canal: botones o lista en WhatsApp, respuestas rápidas en Messenger e Instagram, teclado en Telegram, botones en el widget y texto numerado en correo.
- La respuesta del cliente guarda qué opción eligió (no solo el texto), y también se reconoce cuando escribe el número o el título.
- Los flujos (0063) se construyen encima de esto: cada paso puede preguntar con opciones y seguir según la respuesta.
