# Mensajes con opciones (botones y listas): cómo probarlo en local

> Estado en omni: spec 0062. Sin flag: el botón **Opciones** aparece en el editor de cualquier conversación, salvo en notas y bandejas de correo.

Qué trae:

- **Opciones en el editor**: escribe el texto, toca **Opciones** y completa cada opción (un título de hasta 20 caracteres y, si quieres, una descripción). Debajo, el editor dice cómo lo verá el cliente: botones, una lista o texto numerado.
- **Cada canal a su manera**: WhatsApp muestra hasta 3 opciones sin descripción como botones; más de 3, o con descripción, como una lista que se abre con un botón («Ver opciones» si no escribes otro). Telegram muestra un botón por fila; Messenger e Instagram, respuestas rápidas; el chat web, botones debajo del mensaje. Un canal sin botones (el simulador) recibe el texto con las opciones numeradas.
- **La respuesta del cliente**: cuando toca una opción, entra como su mensaje, con el título como texto y citando el mensaje con opciones. En el hilo se ve «Eligió: …» arriba de la respuesta, y la opción queda marcada en el mensaje que la ofreció. Si cambia de idea, vale la última.
- **Respuesta escrita**: si el cliente escribe el número («2», «2.») o el título (sin importar mayúsculas ni acentos), cuenta como esa opción cuando el último mensaje enviado es uno con opciones de los últimos 7 días.
- **Respuestas guardadas**: una respuesta guardada puede llevar opciones. Al insertarla con `/`, el editor las trae.
- **Reglas**: la acción «Enviar mensaje al cliente» puede llevar opciones, y la condición nueva «Opción elegida en el mensaje» (es una de / tiene un valor / está vacío) reacciona a la respuesta.
- **Sin editar**: un mensaje con opciones no se puede editar, porque el cliente puede haber elegido ya.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Para WhatsApp, sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja.
3. Para Telegram, `make telegram-fake` y crea la bandeja con el token que imprime ([guía de Telegram](../channels/TELEGRAM.md)).

## Paso 1 · Botones en WhatsApp

1. Manda un mensaje del cliente para abrir la ventana de 24 horas:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","name":"Marta Gil","text":"Hola"}'
   ```
2. En la bandeja, **Tomar y responder**. Escribe «¿Con qué te ayudamos?», toca **Opciones** y completa «Ventas» y «Pagos». El aviso dice «El cliente verá botones.». **Enviar**.
3. `curl localhost:9099/_fake/sent` muestra el envío con `"Interactive":"button"` y las dos opciones en `Choices`. Copia su `ID` (un `wamid.FAKE…`).
4. El cliente toca la segunda:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","tap":"<wamid>","option":2}'
   ```
5. En el hilo aparece «Pagos» con «Eligió: Pagos» arriba y la cita del mensaje; en el mensaje con opciones, «Pagos» queda marcada.

## Paso 2 · Lista en WhatsApp

1. Manda otro mensaje con 4 opciones, o con una descripción en alguna. El aviso cambia a «El cliente verá una lista…» y aparece **Texto del botón de la lista**.
2. En `/_fake/sent` el envío tiene `"Interactive":"list"` y `ListButton` con «Ver opciones» o el texto que escribiste.
3. Tócala con `tap` como en el paso 1: entra igual, como respuesta de lista.

## Paso 3 · Respuesta escrita

1. Con el último mensaje enviado siendo uno con opciones, el cliente escribe el número o el título:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","text":"1"}'
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","text":"ventas"}'
   ```
2. Los dos cuentan como «Ventas». Si mandas antes un mensaje común del equipo, un «1» vuelve a ser texto común.

## Paso 4 · Telegram

1. Desde la bandeja de Telegram, responde con opciones a un mensaje del cliente.
2. `curl localhost:9098/_fake/sent` muestra el envío con `Keyboard` (un botón por fila). Copia su `MessageID`.
3. El cliente toca la primera:
   ```bash
   curl -X POST localhost:9098/_fake/tap -d '{"from":5550001,"message_id":<MessageID>,"option":1}'
   ```
4. omni responde la pulsación en la misma respuesta del webhook (`answerCallbackQuery`), y en el hilo aparece «Eligió: …».

## Paso 5 · Chat web

1. Sigue la [guía del chat web](../webchat/README.md) hasta tener una conversación con un visitante.
2. Responde con opciones: el visitante ve un botón por opción debajo del mensaje.
3. Toca una en el widget: queda marcada y en la bandeja aparece «Eligió: …».

## Paso 6 · Respuestas guardadas y reglas

1. **Automatización e IA → Respuestas → Nueva respuesta**: escribe el texto, toca **Opciones** y completa dos. Guarda.
2. En una conversación, escribe `/` y elige esa respuesta: el editor trae el texto y las opciones.
3. **Automatización e IA → Reglas → Nueva regla**, evento «Llega un mensaje del cliente»:
   - Condición «Opción elegida en el mensaje» **es una de** «Pagos».
   - Acción «Agregar etiquetas» `pagos`.
4. Repite el paso 1 tocando «Pagos»: la conversación queda con la etiqueta `pagos`.
5. Una regla también puede mandar opciones: en la acción «Enviar mensaje al cliente», toca **Opciones** (el texto queda en 1024 caracteres como máximo).

## Qué revisar si algo falla

- **El botón Opciones no aparece**: no está en notas ni en bandejas de correo; tampoco con la ventana de WhatsApp cerrada.
- **«Las opciones van solo con texto…»**: quita los archivos y la cita del mensaje.
- **Telegram no recibe las pulsaciones**: una bandeja creada antes de esta versión se vuelve a registrar sola en la próxima revisión de salud; en la pestaña de salud de la bandeja, **Comprobar ahora** lo hace en el momento.
