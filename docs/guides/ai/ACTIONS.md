# Acciones del asistente de IA: cómo probarlo en local

> Estado en omni: spec 0064, segunda parte. Todas empiezan apagadas, salvo la nota al equipo al traspasar. Se encienden en **Automatización e IA → Asistente y modelos → Asistente → Acciones**.

Qué trae:

- **Poner etiquetas**: solo las de la lista que escribe el admin.
- **Cambiar la prioridad**.
- **Guardar datos del contacto**: nombre, correo o teléfono que el cliente da, solo si el contacto no lo tiene (nunca pisa lo guardado) y con la misma validación del formulario.
- **Llenar atributos de la conversación**: solo los que marque el admin, validados como en el panel.
- **Pasar a un equipo**: el admin elige los equipos y escribe cuándo usar cada uno. La conversación queda en la cola de ese equipo.
- **Resolver**: cuando el cliente dice que ya está, con la despedida que escribe el admin.
- **Nota al equipo**: al traspasar, una nota interna con lo que el cliente necesita.

omni comprueba cada acción contra lo marcado: lo que no está permitido no se hace y la línea de tiempo dice «El asistente de IA no pudo poner la etiqueta «vip»». La respuesta al cliente sale igual. Hasta 5 acciones por turno.

A diferencia de Captain de Chatwoot, donde el modelo decide qué herramientas usar con lo que el admin describe, en omni el modelo solo propone y omni decide.

## Paso 0 · Preparar

1. Sigue el [paso 0 de la guía del asistente](./ASSISTANT.md): `make ai-fake`, el asistente activo, la FAQ, un canal de prueba (`make whatsapp-fake`) y la regla **Atender con IA** para conversaciones nuevas.
2. **Ajustes → Equipos**: crea el equipo «Ventas».

El proveedor falso, como asistente: «etiqueta X» pide esa etiqueta, «urgente» pide prioridad urgente, «mi correo es X» pide guardar el correo; «ventas» pasa al equipo 1 con una nota; «ya está resuelto» pide resolver. Solo lo hace si el prompt ofrece esas acciones.

## Paso 1 · Encender las acciones

1. **Automatización e IA → Asistente y modelos → Asistente**, sección **Acciones**:
   - **Poner etiquetas** con «facturación».
   - **Cambiar la prioridad** y **Guardar datos del contacto**.
   - **Pasar a un equipo**: marca «Ventas» y en **Cuándo pasar a Ventas** escribe «Si quiere comprar».
   - **Resolver cuando el cliente dice que ya está**, despedida «¡Gracias por escribir!».
2. **Guardar**. Si dejas una lista vacía, el formulario no deja guardar.
3. En **Chat de prueba** escribe «Pongan la etiqueta vip, es urgente»: debajo de la respuesta salen **Prioridad: urgent · simulada** y **Etiqueta: vip · no permitida**. Nada cambia en ninguna conversación.

## Paso 2 · En una conversación

1. Escribe como cliente:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550301","name":"Carla","text":"Pongan la etiqueta facturación, es urgente, mi correo es carla@example.com"}'
   ```
2. El asistente responde «Anotado, gracias.». En la conversación: etiqueta **facturación**, prioridad **Urgente**, y en el panel el contacto tiene el correo. La línea de tiempo dice que lo hizo el asistente.
3. Manda «Y la etiqueta vip, mi correo es otro@example.com»: la línea de tiempo dice que no pudo poner «vip» ni guardar el correo (ya tenía uno). El correo sigue siendo el primero.

## Paso 3 · Pasar a un equipo y resolver

1. Con otro cliente (`"from":"5491155550302"`): «Quiero hablar con ventas para comprar». La conversación queda en la cola de **Ventas**, la línea de tiempo dice «El asistente de IA pasó la conversación a un equipo» y hay una nota interna «Quiere comprar: …».
2. Con un tercero (`"from":"5491155550303"`): «Ya está resuelto, gracias». Llega «¡Gracias por escribir!» y la conversación queda **Resuelta**. Si la bandeja exige un atributo para resolver (spec 0053), la pasa a las personas.

## Qué falta (llega después)

- Las acciones externas ya están: mira [EXTERNAL_ACTIONS.md](./EXTERNAL_ACTIONS.md).
