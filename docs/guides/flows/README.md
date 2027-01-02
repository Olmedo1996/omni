# Flujos de conversación: cómo probarlo en local

> Estado en omni: spec 0063. Sin flag: la pestaña **Flujos** aparece en **Automatización e IA → Reglas** para quien administra la empresa.

Qué trae:

- **Constructor visual**: un lienzo a todo el ancho con la paleta de bloques a la izquierda y los ajustes del bloque o la flecha elegidos a la derecha. Arrastra un bloque al lienzo o tócalo en la paleta; con un bloque elegido, el nuevo va después y queda conectado a su primera salida libre. Cada salida tiene nombre («Ventas», «Otra respuesta», «Sí», «No») y se conecta arrastrando desde su punto.
- **Bloques**: Inicio, Mensaje, Pregunta con opciones (botones o lista, con una salida por opción), Pedir un dato (correo, teléfono, número o texto, con reintentos), Condición (Sí o No, con las condiciones de las reglas), Acción (etiquetas, prioridad, equipo, persona), Esperar, Pasar a una persona, Pasar al asistente de IA y Fin.
- **Guardado solo**: cada cambio se guarda al momento; arriba dice «Guardado». Ctrl+Z deshace y Ctrl+Shift+Z rehace; Supr borra lo elegido; las flechas del teclado mueven un bloque elegido.
- **Problemas a la vista**: un bloque con algo que corregir queda en rojo con su cantidad, y el panel del flujo (sin nada elegido) los lista con «Ir al bloque».
- **Probar**: un chat a la derecha que corre el borrador como si fueras el cliente, con el bloque actual resaltado. No envía mensajes ni cambia conversaciones.
- **Versiones**: **Publicar** guarda una versión; las conversaciones que ya están en el flujo siguen con la versión con la que empezaron.
- **En la conversación**: el aviso «El flujo «…» atiende esta conversación» con **Tomar** y **Detener**, el chip «Flujo» en la lista y los mensajes del flujo con su nombre. Si una persona responde, se asigna, resuelve o pospone la conversación, el flujo se detiene solo.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Necesitas una bandeja que reciba mensajes. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja. Con el simulador también funciona (las opciones llegan como texto numerado).

## Paso 1 · Armar un menú

1. **Automatización e IA → Reglas → Flujos → Nuevo flujo**, ponle «Bienvenida» y **Crear y abrir**.
2. Toca el bloque **Inicio** y luego **Pregunta con opciones** en la paleta: aparece conectado. A la derecha escribe «¿Con qué te ayudamos?» y las opciones «Ventas» y «Soporte».
3. Con la pregunta elegida, toca **Pasar a una persona**: queda conectado a «Ventas». En su panel elige un equipo si quieres.
4. Vuelve a tocar la pregunta y agrega **Pedir un dato**: queda en «Soporte». Escribe «¿Cuál es tu correo?», guarda la respuesta como `correo`, espera «Un correo» y guárdala también en «Correo del contacto».
5. Con el bloque de pedir un dato elegido, agrega **Pasar a una persona**.
6. Sin nada elegido, el panel del flujo dice «No hay problemas: puedes publicar». Si falta algo, el bloque está en rojo y la lista lleva a él.

## Paso 2 · Probar

1. **Probar → Empezar**: el chat muestra la pregunta con sus botones y el bloque queda resaltado.
2. Toca **Soporte**, escribe `hola` (no es un correo): el flujo repite la pregunta. Escribe `marta@example.com`: dice que guardaría el correo y que pasaría la conversación a una persona.
3. **Dejar pasar el tiempo** simula que el cliente no responde y sigue por «Sin respuesta».

## Paso 3 · Publicar y conectarlo a una regla

1. **Publicar**: arriba dice «Publicaste la versión 1» y el estado pasa a «Publicado v1».
2. En **Reglas → Nueva regla**: evento «Se crea una conversación», acción **Iniciar flujo** y elige «Bienvenida». Guarda.

## Paso 4 · Con un cliente

1. Manda un mensaje del cliente desde un número nuevo:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550199","name":"Marta Gil","text":"Hola"}'
   ```
2. En la bandeja, la conversación queda pendiente con el chip «Flujo» y el aviso arriba del editor. El mensaje del flujo aparece con su nombre.
3. `curl localhost:9099/_fake/sent` muestra la pregunta con botones. Toca «Soporte» con el `tap` del [paso 1 de la guía de opciones](../options/README.md) y responde el correo con otro `inbound`.
4. El flujo guarda el correo en el contacto, deja una nota con las respuestas y la conversación queda pendiente para el equipo. En el hilo se ven «El flujo «Bienvenida» empezó…» y «El flujo pasó la conversación a una persona».
5. Repite con otro número y, mientras el flujo espera, toca **Tomar** o **Detener**, o responde tú: el flujo se detiene y el hilo lo cuenta.
