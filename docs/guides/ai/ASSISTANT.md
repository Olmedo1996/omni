# Asistente de IA: cómo probarlo en local

> Estado en omni: spec 0048. Sin flag: no hace nada hasta que un admin lo activa en **Automatización e IA → Asistente y modelos → Asistente** y una regla usa la acción **Atender con IA**.

Qué trae:

- Un **asistente por empresa** que contesta a los clientes con la base de conocimiento (spec 0041), con nombre, indicaciones, límites, mensaje de traspaso, modelo propio (o el de **Sugerir respuestas**) y un tope de respuestas por conversación (5 por defecto, de 1 a 20).
- Lo pone a trabajar una **regla de automatización** con la acción **Atender con IA**. Mientras atiende, la conversación queda **Pendiente** y sin responsable, con el chip **IA** en la lista y un aviso arriba con **Tomar** y **Detener**.
- **Pasa la conversación a las personas** (con el mensaje de traspaso y el motivo en la línea de tiempo) cuando no sabe la respuesta, cuando el cliente pide una persona, al llegar al tope, si la IA no está disponible (apagada, sin presupuesto, proveedor caído), si la ventana del canal está cerrada o si el cliente manda algo que no es texto.
- **Una persona manda siempre**: si contesta, la conversación queda para ella (si es miembro de la bandeja) y el asistente se calla, también si estaba esperando al proveedor. **Detener** la deja en la cola sin contestar.
- Solo usa **enlaces que están en la base**: cualquier otro se quita de la respuesta.
- **Chat de prueba** en los ajustes: prueba lo que está escrito, sin guardarlo ni enviar nada; cuenta como uso de IA.

A diferencia de Captain de Chatwoot, que a veces se queda callado sin avisar, omni siempre deja dicho en la línea de tiempo por qué pasó la conversación a las personas.

## Paso 0 · Preparar

1. Sigue el [paso 0 de la guía de IA](./README.md) (`make ai-fake`, `AI_ALLOW_PRIVATE_NETWORK=true`) y los pasos 1 a 3: un proveedor «IA falsa», el modelo `fake-chat` elegido en **Sugerir respuestas** y un modelo `fake-embedding` en **Embeddings**.
2. En **Conocimiento**, crea una FAQ publicada: pregunta «¿Hacen envíos?», respuesta «Hacemos envíos a todo el país en 48 horas. Más información en https://acme.example/envios».
3. Un canal para escribir como cliente, por ejemplo WhatsApp con el Meta falso (`make whatsapp-fake`, [paso 0 de su guía](../channels/WHATSAPP_CLOUD_API.md)). Apaga la asignación automática de esa bandeja para ver mejor el estado.

El proveedor falso responde como asistente así: si el cliente pide «humano» o «persona», pasa la conversación; si recibe un fragmento de la base, contesta repitiendo la pregunta y el título y enlace del fragmento (y agrega un enlace inventado, que omni debe quitar); si no recibe nada de la base, pasa la conversación porque no sabe.

## Paso 1 · Configurar y probar

1. **Automatización e IA → Asistente y modelos → Asistente**. Nombre «Lucía», marca **Asistente activo**, tope **2**.
2. En **Chat de prueba** escribe «¿Hacen envíos?» y **Enviar**: responde con el título de la FAQ y su enlace, muestra **Fuentes** y el costo. El enlace inventado no aparece.
3. Escribe «Quiero hablar con un humano»: aparece «Pasaría a una persona: el cliente la pidió» y el chat se cierra. **Empezar de nuevo** lo limpia.
4. **Guardar**. Nada de lo anterior se envió a ningún cliente; en **Uso**, la función **Asistente** cuenta las pruebas.

## Paso 2 · La regla

1. **Automatizaciones** → **Nueva regla**: evento **Se crea una conversación**, sin condiciones, acción **Atender con IA**. Guárdala y actívala.
2. Prueba agregar **Resolver** o **Asignar a una persona** en la misma regla: el formulario no deja guardar, porque el asistente atiende una conversación pendiente sin nadie asignado.

## Paso 3 · Una conversación atendida por la IA

1. Escribe como un cliente nuevo:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550101","name":"Carla Ruiz","text":"¿Hacen envíos a Córdoba?"}'
   ```
2. A los pocos segundos (espera 3 s por si el cliente manda varios mensajes seguidos) llega la respuesta de «Lucía». En la bandeja la conversación está **Pendiente**, sin responsable y con el chip **IA**; al abrirla, el aviso dice que la atiende el asistente, y el mensaje lleva la etiqueta del asistente.
3. Manda «¿Y a Rosario?»: segunda respuesta. Manda una tercera pregunta: llegó al tope, sale «Te paso con una persona del equipo…» y la línea de tiempo dice «pasó la conversación a las personas: llegó a su tope de respuestas». La conversación queda **Abierta** en la cola.

## Paso 4 · Una persona toma el control

1. Con otro cliente (`"from":"5491155550102"`), espera la primera respuesta del asistente.
2. Contesta tú desde el redactor: la conversación pasa a ser tuya, el aviso desaparece y la línea de tiempo dice «dejó de atender: respondió una persona». Los mensajes siguientes del cliente ya no los contesta la IA.
3. Con un tercer cliente, pulsa **Detener** en el aviso: la conversación queda en la cola sin responsable. **Tomar** hace lo mismo y te la asigna.

## Paso 5 · Cuando la IA no está

1. Apaga **Asistente activo** y guarda: un cliente nuevo queda en la cola y el **Historial** de la regla dice «no se pudo (la IA está apagada)».
2. Con el asistente activo pero el proveedor fallando (`curl -X POST localhost:9095/_fake/fail -d '{"status":500,"code":"server_error"}'`), el cliente recibe el mensaje de traspaso y la línea de tiempo dice «la IA no estaba disponible». Vuelve a la normalidad con `curl -X POST localhost:9095/_fake/fail -d '{}'`.

## Paso 6 · Lo que hizo la IA

1. Con un cliente nuevo que la IA esté atendiendo, ve a la bandeja y pulsa la pestaña **Atendidas por IA**: muestra solo las conversaciones que la IA atiende ahora. Al traspasarla o tomarla, sale de esa pestaña.
2. Abre **Informes → Asistente de IA** (como admin o supervisor). Con los pasos anteriores verás, para los últimos 30 días:
   - **Atendidas por IA**: cada vez que empezó a atender una conversación.
   - **Traspasadas** y, debajo, **Por qué las traspasó** (en el paso 3, «Llegó al tope de respuestas»; en el paso 5, «El proveedor de IA falló»).
   - **Tomadas por una persona**: las del paso 4 (contestaste o pulsaste Detener).
   - **Sin traspaso**: las que sigue atendiendo o que terminaron al resolverlas, posponerlas o asignarlas.
3. Los filtros de bandeja y equipo cambian los números; el de agente no aparece en esta pestaña.

## Qué falta (llega después)

- Las acciones incluidas y externas ya están: mira [ACTIONS.md](./ACTIONS.md) y [EXTERNAL_ACTIONS.md](./EXTERNAL_ACTIONS.md).
- La memoria del contacto ya está: mira [MEMORY.md](./MEMORY.md).
