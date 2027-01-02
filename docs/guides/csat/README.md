# Encuestas de satisfacción: cómo probarlas en local

> Estado en omni: spec 0042. Sin flag: cada bandeja empieza con la encuesta apagada. La pestaña **Encuesta** de la bandeja la ven los administradores; **Informes → Satisfacción**, quienes ven informes; **Mis métricas** muestra tu propia satisfacción.

Qué trae:

- **Encuesta por bandeja**: encendida o apagada, su texto (hasta 500 caracteres; vacío usa el de siempre), **Días para responder** (1 a 90, 7 por defecto) y **Qué conversaciones** (todas, solo con alguna etiqueta o solo sin ninguna).
- **Cuándo se envía**: al resolver una conversación que alguien del equipo respondió. Una por resolución, y nunca dos en 24 h en la misma conversación. Va como mensaje automático «Encuesta» con un enlace a `/survey/<token>`, en cualquier canal (chat web incluido).
- **Cuándo no**: si nadie del equipo respondió, si la etiqueta no cumple la regla, o si al cliente no se le puede escribir (por ejemplo, la ventana de 24 h de WhatsApp cerrada). En los dos últimos casos el hilo lo dice («No se envió la encuesta…»).
- **Página pública**: cinco caras de «Muy mal» a «Excelente», comentario opcional, **Enviar**. Mientras la encuesta está abierta el cliente puede cambiar su respuesta; después, «Esta encuesta ya no recibe respuestas.».
- **En la conversación**: el hilo muestra «Se envió la encuesta…» y «El cliente calificó N de 5»; el panel de la derecha, la calificación y el comentario.
- **Reglas**: el evento **Un cliente responde la encuesta de satisfacción** con la condición **Calificación de la encuesta** (por ejemplo, 1 y 2 para avisar a un supervisor).
- **Informes → Satisfacción**: puntaje (4 y 5 sobre el total), respuestas, tasa de respuesta, distribución y la lista de respuestas con filtro por calificación y CSV. Toma los filtros de bandeja, equipo y agente.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Necesitas una bandeja con mensajes. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja. Con el chat web también sirve: el cliente recibe el enlace en el propio chat.

## Paso 1 · Encender la encuesta

1. **Ajustes → Bandejas** → tu bandeja → pestaña **Encuesta**.
2. Marca **Enviar la encuesta al resolver**, escribe un texto propio y mira **Así la ve el cliente**.
3. Prueba el error: elige «Solo con alguna de estas etiquetas» sin escribir etiquetas y **Guardar** muestra «Escribe al menos una etiqueta.». Vuelve a «Todas las conversaciones resueltas» y **Guardar**: «Encuesta guardada.».

## Paso 2 · Resolver una conversación respondida

1. Manda un mensaje de un cliente:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","name":"Marta Gil","text":"Hola, ¿me ayudan con un pedido?"}'
   ```
2. En la bandeja, **Tomar y responder**, escribe una respuesta y **Enviar**. Luego **Resolver**.
3. En unos segundos el hilo muestra el mensaje «Encuesta» con el enlace y la línea «Se envió la encuesta de satisfacción». En el Meta falso el cliente lo recibe como un mensaje más (`curl localhost:9099/_fake/sent`).
4. Prueba la regla de «nadie respondió»: otro cliente (`"from":"5491155550102"`) y **Resolver** sin responder: no se envía nada.

## Paso 3 · Responder como cliente

1. Abre el enlace del mensaje en una ventana privada (sin sesión).
2. **Enviar** sin elegir cara muestra «Elige una calificación.». Elige **Bien**, escribe un comentario y **Enviar**: «¡Gracias por tu respuesta!» con la fecha hasta la que puedes cambiarla.
3. **Cambiar mi respuesta** → **Excelente** → **Enviar**. En la conversación, el hilo dice «El cliente calificó 5 de 5» y el panel, «5 de 5 · Excelente» con el comentario.
4. Un enlace mal copiado muestra «No encontramos esta encuesta. Revisa el enlace.».

## Paso 4 · Reaccionar con una regla

1. **Automatizaciones → Nueva regla**: evento **Un cliente responde la encuesta de satisfacción**, condición **Calificación de la encuesta** en «1 · Muy mal» y «2 · Mal», acción **Cambiar prioridad** a «Urgente». Guárdala y actívala.
2. Repite los pasos 2 y 3 con otro cliente y califica **Muy mal**: la conversación pasa a urgente y el historial de la regla lo dice.

## Paso 5 · Leer los informes

1. **Informes → Satisfacción**: el puntaje, las respuestas, la tasa de respuesta («N de M encuestas enviadas.») y la distribución por cara.
2. Filtra por **Calificación** y descarga el **CSV**: fecha, conversación, contacto, agente, calificación y comentario.
3. **Mis métricas** muestra «Mi satisfacción» con lo que te calificaron a ti.

En el chat web el cliente califica dentro del chat, con una tarjeta (spec 0079): mira el Paso 8 de la [guía del chat web](../webchat/README.md).

## Qué no trae todavía

- Plantilla de WhatsApp para encuestar con la ventana de 24 h cerrada.
