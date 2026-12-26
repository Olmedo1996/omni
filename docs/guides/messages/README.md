# Citar, editar y borrar mensajes: cómo probarlo en local

> Estado en omni: spec 0055, las dos partes. Sin flag: cualquiera que pueda responder en la conversación puede citar; editar es solo para quien escribió el mensaje, y borrar para quien lo escribió o una persona administradora.

Qué trae:

- **Responder a un mensaje**: al pasar el mouse sobre un mensaje aparece **Responder**. El mensaje queda encima del editor («Respondiendo a …») y la respuesta lo cita. La X o Escape quitan la cita y dejan el texto.
- **El cliente lo ve como respuesta** en WhatsApp y Telegram. En el correo, la respuesta contesta ese correo. En Messenger e Instagram la cita queda en omni y el editor lo avisa: «Este canal no muestra citas».
- **Citas del cliente**: cuando el cliente responde a un mensaje en WhatsApp, Telegram, Messenger o Instagram, la cita aparece arriba de su mensaje. Si cita algo que omni no tiene (un mensaje de antes de conectar la bandeja), dice «Mensaje no disponible».
- **Ir al citado**: tocar la cita lleva al mensaje original y lo marca un momento.
- **Notas**: una nota puede citar cualquier mensaje o nota. Un mensaje al cliente nunca cita una nota.
- **Chat web**: el visitante ve las citas del equipo encima de cada respuesta, y puede citar con **Responder** debajo de cada mensaje.
- **Editar**: el lápiz sobre tu propio mensaje lo abre en el lugar. **Guardar** (o Ctrl+Enter) manda el cambio al canal; **Cancelar** o Escape lo dejan como estaba. Si el canal no lo acepta, el texto queda igual y el editor sigue abierto. Al lado de la hora aparece «editado»; tocarlo muestra las versiones anteriores.
- **Borrar**: la papelera pide confirmar. En un canal que borra (Telegram, chat web), el cliente también deja de verlo. En omni queda «Borraste este mensaje» o «Ana borró este mensaje»; el texto y sus archivos se eliminan.
- **Qué canal permite qué**: Telegram edita y borra hasta 48 horas después; el chat web siempre. WhatsApp, Messenger, Instagram y el correo no dejan cambiar lo enviado: ahí los botones no aparecen. Una nota se edita y se borra siempre, solo en omni.
- **Lo que hace el cliente**: si el cliente edita un mensaje en Telegram, omni muestra el texto nuevo con «editado». Si lo borra en Messenger o Instagram, omni dice «El contacto borró este mensaje», y una persona administradora puede tocar «Ver lo que decía».

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Para WhatsApp, sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja.

## Paso 1 · El cliente cita (WhatsApp)

1. Manda un mensaje del cliente y guarda el `wamid` que devuelve:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","name":"Marta Gil","text":"¿Tienen el talle M?"}'
   ```
2. Ahora el cliente responde a ese mensaje:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","text":"y en azul","reply_to":"<wamid>"}'
   ```
3. En la bandeja, «y en azul» muestra arriba «Contacto · ¿Tienen el talle M?». Tócala: el primer mensaje se marca.
4. Cita algo que omni no tiene con `"reply_to":"wamid.otro"`: el mensaje dice «Mensaje no disponible».

## Paso 2 · Responder a un mensaje (WhatsApp)

1. **Tomar y responder**. Pasa el mouse sobre «¿Tienen el talle M?» y toca **Responder**.
2. Encima del editor aparece «Respondiendo a Contacto». Escribe «Sí, hay» y **Enviar**.
3. `curl localhost:9099/_fake/sent` muestra el envío con `ReplyTo` igual al `wamid` del paso 1: en el teléfono se ve como respuesta.
4. Vuelve a tocar **Responder** y luego Escape: la cita desaparece y el texto queda.

## Paso 3 · Notas

1. Cambia a **Nota**, toca **Responder** sobre una nota y envía: la nota cita la nota.
2. Con **Responder** sobre una nota, cambia a **Responder** (mensaje al cliente) y envía: el mensaje sale sin la cita, porque el cliente nunca vio la nota.

## Paso 4 · Telegram y chat web

- Telegram (`make telegram-fake`): igual que WhatsApp; la respuesta lleva `reply_parameters` con el mensaje del cliente.
- Chat web: responde citando un mensaje del visitante; en el widget, la respuesta muestra la cita arriba.

## Paso 5 · Editar y borrar (Telegram)

1. Con `make telegram-fake` y la bandeja creada, manda un mensaje del cliente. La respuesta trae su `message_id`:
   ```bash
   curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"name":"Beto Ruiz","text":"¿Llega hoy?"}'
   ```
2. Toma la conversación y responde «Sale mañana».
3. Pasa el mouse sobre tu mensaje, toca el **lápiz**, cambia el texto a «Sale hoy» y **Guardar**. `curl localhost:9098/_fake/sent` muestra ese mensaje con `"edited_to":"Sale hoy"`.
4. Toca «editado» al lado de la hora: aparece «Sale mañana» como versión anterior.
5. Toca la **papelera** y confirma. En `/_fake/sent` el mensaje queda con `"deleted":true`, y en omni dice «Borraste este mensaje».
6. Para ver qué pasa cuando Telegram ya no deja cambiarlo: `curl -X POST localhost:9098/_fake/refuse -d '{"refuse":true}'`, edita otro mensaje y guarda. Aparece «El canal no aceptó el cambio» y el texto queda igual. Vuelve con `{"refuse":false}`.
7. El cliente edita: `curl -X POST localhost:9098/_fake/edit -d '{"from":5550001,"message_id":<el del paso 1>,"text":"¿Llega hoy a la tarde?"}'`. En omni el mensaje cambia y dice «editado».

> Una bandeja de Telegram creada antes de esta versión se vuelve a registrar sola en la próxima revisión de conexión, para recibir las ediciones del cliente. Para no esperar, abre **Conexión** y toca **Comprobar ahora**.

## Paso 6 · Notas y chat web

1. Escribe una nota, edítala y bórrala: no pide nada al canal y solo la ve tu equipo.
2. En el chat web, edita una respuesta: el visitante ve el texto nuevo con «editado». Bórrala: el visitante ve «Mensaje borrado».
3. En el widget, toca **Responder** debajo de un mensaje del equipo y escribe: encima del editor dice «Respondiendo a …» y en omni el mensaje del visitante llega con la cita.
