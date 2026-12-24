# Reacciones a mensajes: cómo probarlas en local

> Estado en omni: spec 0045. Sin flag: los canales que admiten reacciones las muestran solos. Cualquiera que pueda responder en la conversación puede reaccionar.

Qué trae:

- **Reacciones del cliente**: cuando el cliente reacciona en WhatsApp, Telegram o el chat web, el mensaje muestra el emoji debajo, con «El contacto». Si la quita, desaparece. Una reacción no reabre la conversación, no avisa a nadie y no cuenta como respuesta.
- **Reacción de la empresa**: en un mensaje del cliente, el botón con la carita (aparece al pasar el mouse) abre seis reacciones rápidas: 👍 ❤️ 🔥 🎉 😢 🙏. Hay una sola reacción de la empresa por mensaje; elegir otra la cambia y tocar la misma la quita. El cliente la recibe en su app.
- **Estado del envío**: mientras se envía, el chip se ve atenuado; si el canal la rechaza, el chip queda con borde rojo y dice «no se pudo enviar».
- **Límites del canal**: en WhatsApp solo con la ventana de 24 h abierta y en mensajes de hasta 30 días; el botón queda desactivado y explica por qué. No se reacciona a los propios mensajes de la empresa.
- **Reacciones del equipo**: en una nota interna, o en un canal sin reacciones (correo), cada persona del equipo puede poner la suya. Solo la ve el equipo y el menú lo dice: «Solo la ve tu equipo».
- **Chat web**: el visitante reacciona a los mensajes del equipo con el botón «+» debajo de cada uno, y ve la reacción del equipo en los suyos.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Para WhatsApp, sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja. Para el chat web, la [guía del chat web](../webchat/README.md).

## Paso 1 · El cliente reacciona (WhatsApp)

1. Manda un mensaje del cliente:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","name":"Marta Gil","text":"Hola, ¿tienen envío?"}'
   ```
2. En la bandeja, **Tomar y responder**, escribe una respuesta y **Enviar**.
3. Busca el id de tu respuesta en lo que recibió el Meta falso (`curl localhost:9099/_fake/sent`, el campo `ID` del último mensaje) y reacciona como cliente:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","react_to":"<ID>","emoji":"❤️"}'
   ```
4. Debajo de tu respuesta aparece «❤️» sin recargar; el chip dice «❤️: El contacto». La conversación no cambia de estado ni suma no leídos.
5. Quítala con el mismo comando y `"emoji":""`: el chip desaparece.

## Paso 2 · La empresa reacciona (WhatsApp)

1. Pasa el mouse sobre el mensaje de Marta y toca **Reaccionar** → **👍**. El chip «👍» aparece enseguida.
2. `curl localhost:9099/_fake/sent` muestra un envío con `ReactTo` igual al id del mensaje de Marta y `Emoji` 👍.
3. Toca **Reaccionar** → **🔥**: cambia la reacción (otro envío con 🔥). Toca el chip «🔥»: la quita (envío con `Emoji` vacío).
4. Prueba un límite: en un mensaje de un cliente que escribió hace más de 24 h, el botón está desactivado y su ayuda dice «No se puede reaccionar: el contacto no escribió en las últimas 24 horas».

## Paso 3 · Notas del equipo

1. Escribe una nota interna en la conversación.
2. **Reaccionar** → **🎉**: el menú dice «Solo la ve tu equipo». Nada se envía al Meta falso (`/_fake/sent` no cambia).
3. Entra con otra persona del equipo y reacciona con 🎉 también: el chip muestra 2 y, al pasar el mouse, los dos nombres.

## Paso 4 · Chat web

1. Con el widget abierto en tu sitio de prueba, escribe como visitante y responde desde la bandeja.
2. En el widget, debajo de la respuesta, toca **+** → **❤️**. En la bandeja aparece «❤️: El contacto» al instante.
3. En la bandeja, reacciona al mensaje del visitante con 👍: el widget lo muestra debajo de su mensaje («👍: reacción del equipo»).

## Qué mirar si algo falla

- Una reacción que el canal rechaza queda en rojo; el detalle está en los registros del trabajo `conversations.send_reaction` (sin el contenido de los mensajes).
- En Telegram el bot necesita recibir `message_reaction`: omni lo pide al registrar el webhook, y la revisión de salud periódica vuelve a registrar sola los webhooks de bandejas anteriores a este cambio. Telegram solo entrega reacciones de chats privados si el usuario reacciona en su app; los bots no ven reacciones anónimas de grupos.
