# Citar mensajes: cómo probarlo en local

> Estado en omni: spec 0055, primera parte. Sin flag: cualquiera que pueda responder en la conversación puede citar. Editar y borrar llegan en la segunda parte.

Qué trae:

- **Responder a un mensaje**: al pasar el mouse sobre un mensaje aparece **Responder**. El mensaje queda encima del editor («Respondiendo a …») y la respuesta lo cita. La X o Escape quitan la cita y dejan el texto.
- **El cliente lo ve como respuesta** en WhatsApp y Telegram. En el correo, la respuesta contesta ese correo. En Messenger e Instagram la cita queda en omni y el editor lo avisa: «Este canal no muestra citas».
- **Citas del cliente**: cuando el cliente responde a un mensaje en WhatsApp, Telegram, Messenger o Instagram, la cita aparece arriba de su mensaje. Si cita algo que omni no tiene (un mensaje de antes de conectar la bandeja), dice «Mensaje no disponible».
- **Ir al citado**: tocar la cita lleva al mensaje original y lo marca un momento.
- **Notas**: una nota puede citar cualquier mensaje o nota. Un mensaje al cliente nunca cita una nota.
- **Chat web**: el visitante ve las citas del equipo encima de cada respuesta.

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

## Qué falta (llega después)

- Editar y borrar mensajes de la empresa donde el canal lo permite, y reflejar las ediciones del cliente (spec 0055, segunda parte).
- Que el visitante del chat web cite desde el widget.
