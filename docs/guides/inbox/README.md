# Bandeja rediseñada: cómo probarlo en local

> Estado en omni: spec 0039 y ADR-0048. Sin flag: la bandeja nueva reemplaza a la anterior. Todo lo que se ve aquí lo ve cualquier persona que tenga acceso a la bandeja; las acciones siguen pidiendo el permiso de siempre.

Qué trae:

- **Paneles sobre fondo**: la lista, el hilo y el panel derecho son tarjetas sobre un fondo gris (`canvas`), con la fuente Geist servida por la propia app.
- **Lista**: barra a la izquierda en la conversación abierta, número de no leídos (hasta «99+»), reloj de arena con el tiempo que el contacto espera respuesta (en naranja pasada una hora), «Escribiendo…» en el chat web, asunto en las de correo, avatar de color fijo por contacto y un menú por fila (botón ⋮ o clic derecho) para abrir, tomar, asignarse, resolver o reabrir.
- **Hilo**: separadores de día («Hoy», «Ayer», fecha) y el día visible fijo arriba al hacer scroll; los mensajes de un mismo autor en menos de 5 minutos van juntos con el nombre una sola vez; la actividad de la conversación (quién la tomó, asignó, resolvió, qué regla actuó, qué atributos cambiaron) como líneas pequeñas, con el botón **Mostrar actividad** para ocultarlas; acciones al pasar el ratón: **Copiar texto** y **Guardar como respuesta predefinida**.
- **Cuadro de respuesta**: en WhatsApp, Telegram y correo, el botón **Aa** muestra la barra de formato (negrita, cursiva, tachado, código, listas y enlace) y funcionan Ctrl/Cmd+B, I, K y Ctrl/Cmd+Shift+X. Ctrl+Z deshace un formato, una mención o una respuesta insertada sin perder lo anterior. El borrador de cada conversación se guarda en el navegador 7 días.
- **Formato por canal**: el texto se guarda en Markdown y el servidor lo convierte al enviar: WhatsApp con sus marcas (`*negrita*`, `_cursiva_`, `~tachado~`) y saltos de línea reales, Telegram en HTML, correo en HTML más texto plano, chat web en texto plano. Lo que llega de clientes, automatizaciones o la API sigue como texto.
- **Panel derecho**: cada sección se pliega y se recuerda por persona; nueva sección **Conversaciones anteriores** del mismo contacto.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración de `messages.format`) y entra con `dev@omni.local`.
2. Levanta el Meta falso y crea una bandeja de WhatsApp siguiendo el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`).
3. Manda tres mensajes de un cliente y uno de otro:
   ```bash
   for t in "Hola" "¿Siguen ahí?" "Necesito ayuda con mi pedido"; do
     curl -s -X POST localhost:9099/_fake/inbound -d "{\"from\":\"5491155550001\",\"name\":\"Ana López\",\"text\":\"$t\"}"; done
   curl -s -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550002","name":"Bruno Díaz","text":"Quiero cambiar de plan"}'
   ```

## Paso 1 · La lista

1. En la bandeja, la fila de Ana muestra un círculo con **3** y, abajo, el reloj de arena con «hace 1 min». La de Bruno, **1**.
2. Pasa el ratón por una fila: el avatar se cambia por la casilla de selección. Marca dos: las casillas quedan visibles en todas.
3. Clic derecho sobre la fila de Bruno: se abre su menú. **Tomar y responder**: la conversación pasa a ser tuya sin abrirla.
4. Abre la de Ana: la fila queda con la barra azul a la izquierda y el número de no leídos desaparece. Ábrela en otra pestaña con otro usuario: para esa persona sigue en **3** (los no leídos son por persona).

## Paso 2 · Escribir con formato

1. En la conversación de Ana pulsa **Tomar y responder**. Escribe `Pedido listo`, selecciona «Pedido» y pulsa Ctrl+B: queda `**Pedido** listo`. Ctrl+Z lo deshace; Ctrl+Y (o Ctrl+Shift+Z) lo rehace.
2. Pulsa **Aa** para ver la barra. Agrega en otra línea `uno` y `dos`, selecciónalas y pulsa **Lista**. Selecciona «listo», pulsa **Enlace**, escribe `https://ejemplo.com` y Enter.
3. **Enviar** (o Ctrl+Enter). En el hilo el mensaje se ve con negrita, lista y enlace. En lo que recibió el Meta falso (`curl localhost:9099/_fake/sent`) el texto llega como `*Pedido* listo (https://ejemplo.com)` seguido de la lista: marcas de WhatsApp, saltos de línea reales y el enlace escrito como «texto (dirección)», sin barras invertidas.
4. En una bandeja de **chat web** no aparece **Aa**: el widget muestra texto plano. En **Nota** tampoco: las notas no llevan formato.

## Paso 3 · Borradores

1. Escribe «a medio escribir» en la conversación de Ana y abre la de Bruno: el cuadro está vacío.
2. Vuelve a la de Ana, o recarga la página: el texto sigue ahí.
3. Envíalo: al volver, el cuadro está vacío. Los borradores que nadie toca se borran solos a los 7 días.

## Paso 4 · El hilo

1. Tres mensajes seguidos de Ana van en un solo grupo: el nombre «Contacto» aparece una vez. Entre ellos y tu respuesta aparece la línea «Tomaste la conversación».
2. Con un hilo de varios días (por ejemplo, cambiando la fecha de tu equipo o con mensajes viejos), al hacer scroll el día visible queda fijo arriba.
3. **Mostrar actividad** (en la cabecera): al apagarlo desaparecen las líneas de actividad; la próxima vez sigue apagado en este navegador.
4. Pasa el ratón por un mensaje: **Copiar texto** lo copia; **Guardar como respuesta predefinida** abre el formulario con ese texto. Dale un atajo, por ejemplo `pedido`, y guárdalo: luego `/pedido` en el cuadro lo inserta.

## Paso 5 · El panel derecho

1. Pliega **Información** y **Acciones de la conversación** y recarga: siguen plegadas para ti; otra persona en este navegador las ve abiertas.
2. Manda otro mensaje de Ana después de resolver su conversación (**Resolver**, y otra vez `curl` con `"from":"5491155550001"`): se abre una conversación nueva y en **Conversaciones anteriores** aparece la resuelta, con su número, estado y vista previa. Clic para abrirla.

## Paso 6 · Correo y Telegram (opcional)

- **Correo** (`make email-fake`, [guía](../email/README.md)): la fila muestra el asunto del último correo. Una respuesta con negrita llega como HTML con `<strong>` y además como texto plano sin los asteriscos.
- **Telegram** (`make telegram-fake`, [guía](../channels/TELEGRAM.md)): la respuesta con formato se manda con `parse_mode: HTML`, también en el pie de un archivo.

## Paso 7 · En el celular

Sin celular a mano, usa las herramientas del navegador (F12 → ícono de celular) con un ancho de 390 px.

1. Abre la bandeja: se ve solo la lista. Toca una conversación: se ve solo la conversación, con **Volver a la lista** arriba a la izquierda.
2. Arriba a la derecha toca el ícono de persona (**Ver el contacto**): el panel del contacto se abre en una hoja lateral. Cambia una etiqueta y ciérrala con la X, **Esc** o tocando fuera; el hilo sigue donde estaba.
3. En un celular de verdad (la app instalada o el navegador), toca el cuadro de respuesta: el teclado sube y el cuadro sigue visible. En el iPhone el cuadro no queda pegado a la barra de inicio.
4. Entre 768 y 1024 px (una tableta) se ven la lista y la conversación, y el contacto se abre con el mismo botón.

## Lo que no hace todavía

- Citar un mensaje y las reacciones: van juntas en su propia spec.
- Fotos de perfil de los contactos: se usan iniciales con un color fijo.
- El hueco para la IA en el cuadro de respuesta llega con la spec 0040; el selector de emojis ya está (spec 0084, ver la guía de adjuntos, paso 6).
- Edición visual del formato (WYSIWYG): se escriben las marcas y el hilo muestra el resultado (ADR-0048).
