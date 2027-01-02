# Memoria de la IA: cómo probarlo en local

> Estado en omni: spec 0064, primera parte. Empieza apagada: no aprende nada hasta que un admin elige de qué conversaciones aprende en **Automatización e IA → Asistente y modelos → Asistente → Memoria**.

Qué trae:

- **Lo que recuerda la IA** de cada contacto: frases cortas (hasta 300 caracteres, 30 por contacto) que la IA anota al **resolver** una conversación, o que escribe una persona del equipo.
- Se ven y se cambian en la **ficha del contacto** y en el **panel de la conversación**: cada recuerdo dice si lo anotó la **IA** o el **Equipo**, y cuándo. **Editar** en el lugar, **Agregar** y **Borrar** con **Deshacer** (unos segundos para arrepentirse).
- **La IA nunca cambia lo que escribe o edita una persona**: si una persona toca un recuerdo, pasa a ser del equipo.
- El **asistente** y el **copiloto** leen el nombre del contacto, los **atributos** que elija el admin y sus recuerdos, como datos de referencia.
- **Qué no recordar**, en palabras del admin. Además omni descarta solo cualquier propuesta con 7 o más dígitos seguidos (teléfonos, tarjetas, documentos), un correo o una contraseña, PIN o token.
- Al **unir contactos** los recuerdos pasan al que queda (y vuelven al deshacer); al **borrar los datos personales** de un contacto se borran sus recuerdos.

A diferencia de Captain de Chatwoot, donde las memorias del contacto solo las ve el equipo, en omni el equipo las controla: puede corregir lo que la IA anotó y la IA respeta esa corrección.

## Paso 0 · Preparar

1. Sigue el [paso 0 de la guía del asistente](./ASSISTANT.md): proveedor «IA falsa» (`make ai-fake`), modelo `fake-chat` en **Sugerir respuestas**, el asistente activo, la FAQ y un canal para escribir como cliente (por ejemplo WhatsApp con `make whatsapp-fake`).
2. La regla de [su paso 2](./ASSISTANT.md#paso-2--la-regla): **Se crea una conversación** → **Atender con IA**. Agrega otra igual con el evento **Se reabre una conversación**, así la IA también atiende al cliente cuando vuelve a escribir.

El proveedor falso anota recuerdos así: si el cliente escribió «mi plan es Pro», propone «Usa el plan Pro»; si escribió un número de 12 dígitos, propone «Su tarjeta es …» (para ver que omni lo descarta). Como asistente, si le preguntan «¿qué plan tengo?» y entre los datos del contacto está «Usa el plan …», responde «Tu plan es …».

## Paso 1 · Encender la memoria

1. **Automatización e IA → Asistente y modelos → Asistente**, sección **Memoria**:
   - **De qué conversaciones aprende**: «Solo de las que respondió la IA».
   - **Qué no recordar**: «Datos de salud».
   - **Datos del contacto que lee**: marca alguno si la empresa tiene atributos de contactos (**Ajustes → Atributos**).
2. **Guardar**. En **Auditoría** queda «Cambió el asistente de IA».
3. En **Chat de prueba**, escribe en **Lo que recordaría de este cliente** «Usa el plan Pro», pregunta «¿Qué plan tengo?» y **Enviar**: responde «Tu plan es Pro». Nada se guarda.

## Paso 2 · Aprende al resolver

1. Escribe como un cliente nuevo, en dos mensajes:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550201","name":"Marta Gil","text":"Hola, mi plan es Pro"}'
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550201","name":"Marta Gil","text":"Mi tarjeta es 4111 1111 1111 1111"}'
   ```
2. Espera la respuesta del asistente, abre la conversación y **Resuelve**.
3. Unos 30 segundos después, en el panel de la derecha, **Lo que recuerda la IA** muestra «Usa el plan Pro» con la marca **IA**. La tarjeta no aparece: omni la descartó.
4. En **Automatización e IA → Asistente y modelos → Uso**, la función **Recordar contactos** cuenta la llamada.

## Paso 3 · Responde con lo que recuerda

1. El mismo cliente vuelve a escribir:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550201","name":"Marta Gil","text":"¿Qué plan tengo?"}'
   ```
2. La conversación se reabre y el asistente contesta «Tu plan es Pro».

## Paso 4 · Una persona corrige

1. En el panel (o en **Contactos** → Marta Gil), **Editar** el recuerdo: «Usa el plan Max» y **Guardar**. Ahora dice **Equipo** con tu nombre.
2. Repite el paso 2 con «mi plan es Pro» y resuelve: el recuerdo de **Equipo** queda como lo dejaste (la IA puede anotar otro aparte, pero no toca el tuyo).
3. **Agregar** «Prefiere WhatsApp». **Borrar** un recuerdo y pulsa **Deshacer** enseguida: vuelve. Bórralo otra vez y espera unos segundos: se borra de verdad. En **Auditoría** quedan los tres cambios.
4. Si dos personas editan el mismo recuerdo a la vez, la segunda ve «Alguien cambió este recuerdo mientras lo editabas».

## Paso 5 · Las otras opciones

1. **De ninguna (apagado)**: resolver ya no anota nada.
2. **De todas las conversaciones resueltas**: también aprende de las que atendió solo una persona.
3. El **Copiloto** de la conversación recibe los mismos datos del contacto que el asistente (nombre, atributos elegidos y recuerdos), aunque la memoria esté apagada: así responde con lo que el equipo ya anotó.

## Qué falta (llega después)

- Las acciones del asistente ya están: mira [ACTIONS.md](./ACTIONS.md).
- Acciones externas (consultar pedidos, crear tickets) con confirmación del cliente.
