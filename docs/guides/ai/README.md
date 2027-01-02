# IA: cómo probarla en local

> Estado en omni: spec 0040 (base de IA). Sin flag. **Automatización e IA → Asistente y modelos** lo ven los administradores; las acciones del redactor y **Resumir** las usa cualquiera que pueda escribir en la conversación.

Qué trae:

- **Proveedores con tu propia clave**: OpenAI, DeepSeek, Anthropic, Google Gemini, Groq, Mistral, OpenRouter, Ollama (local) y cualquiera compatible con OpenAI. La clave se guarda cifrada y nunca vuelve a mostrarse: solo sus 4 últimos caracteres. **Probar** dice si funciona y cuántos modelos ofrece, o por qué falló (clave inválida, sin saldo, modelo inexistente, demasiado lento…).
- **Modelos con su precio** por millón de tokens de entrada y de salida, que copias de la página del proveedor. Sin precio cuenta como gratis.
- **Funciones y límites**: qué modelo usa cada función (reescribir, resumir, sugerir respuesta, clasificar, embeddings), un **presupuesto del mes** en USD que pausa la IA al llegar, con aviso al 80 % y al 100 %, y un tope de **llamadas por persona por día**.
- **Prompts** editables de cada acción, con **Volver al original**.
- **Uso** del mes, en dinero y tokens, por proveedor, modelo, función o persona. Las llamadas fallidas se cuentan pero no cuestan.
- En la conversación: el botón **IA** del redactor (Mejorar, Corregir ortografía, Más amable, Más formal, Más corto, Sugerir respuesta) y **Resumir** en la cabecera. Nada se envía solo: la propuesta queda en un panel con **Reemplazar**, **Insertar debajo** y **Descartar**, y **Ctrl+Z** la deshace. El resumen se puede copiar o guardar como nota privada.
- A la IA solo le llega el nombre de pila del contacto, nunca su correo ni su teléfono, y las notas solo van al resumen.

## Paso 0 · Preparar

1. En `.env` agrega `AI_ALLOW_PRIVATE_NETWORK=true`: sin eso omni no llama a direcciones locales (protege de que un admin apunte la IA a tu red interna).
2. En otra terminal, el proveedor falso, que responde como OpenAI y como Anthropic sin cuenta ni costo:
   ```bash
   make ai-fake    # escucha en 127.0.0.1:9095
   ```
3. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
4. Necesitas una conversación con mensajes. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y manda un mensaje:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"José Pérez","text":"Hola, ¿dónde está mi pedido?"}'
   ```

## Paso 1 · Conectar el proveedor

1. Menú **IA** (en Ajustes) → **Agregar proveedor**.
2. Proveedor **Compatible con OpenAI**, nombre «IA falsa», dirección `http://127.0.0.1:9095/v1`, clave `sk-fake-omni-0000000000000000`. **Guardar**.
3. La fila muestra la clave como «…0000». **Probar** responde «Funciona: ofrece 2 modelos.».
4. Prueba los errores: **Editar**, cambia la clave por `sk-otra` y **Probar**: «No funcionó: la clave del proveedor no es válida.». Vuelve a poner la buena.
5. Con una cuenta real, agrega por ejemplo **DeepSeek** o **OpenAI** con tu clave: la dirección queda vacía y omni usa la del proveedor.

## Paso 2 · Modelo y precio

1. Pestaña **Modelos** → **Agregar modelo**: proveedor «IA falsa», modelo `fake-chat`, uso **Texto**, entrada `1000`, salida `2000` (precios altos a propósito, para ver el costo en el paso 5). **Guardar**.
2. **Probar** en la fila: «El modelo respondió.». Un modelo llamado `missing` responde «No funcionó: el modelo no existe en el proveedor.».

## Paso 3 · Elegir modelos y límites

1. Pestaña **Funciones y límites**: elige `fake-chat · IA falsa` para **Reescribir borradores**, **Resumir conversaciones** y **Sugerir respuestas**.
2. **Presupuesto del mes** `1` y **Llamadas por persona por día** `200`. **Guardar**: aparece «Gastado en <mes>: US$ 0,00 de US$ 1,00».

## Paso 4 · Usarla en la conversación

1. Abre la conversación de José y **Tomar y responder**.
2. Escribe «ya sale hoy», botón **IA** → **Más amable**: mientras espera dice «La IA está escribiendo…» y se puede **Cancelar**. La propuesta («Rewritten: …») aparece encima del cuadro.
3. **Insertar debajo** la agrega bajo tu texto; **Ctrl+Z** la quita. Repite y prueba **Reemplazar** y **Descartar**. Nada se envía hasta que pulses **Enviar**.
4. Con el cuadro vacío, **IA** → **Sugerir respuesta** propone «Suggested reply». Las opciones de reescribir están apagadas sin borrador.
5. **Resumir** en la cabecera abre «Resumen de la conversación» («Summary: N lines»). **Guardar como nota** lo deja como nota privada en el hilo.
6. Fallas del proveedor, sin tocar omni:
   ```bash
   curl -X POST localhost:9095/_fake/fail -d '{"status":429,"code":"insufficient_quota"}'
   ```
   **IA** → **Más amable** muestra «La IA no respondió: el proveedor no tiene saldo o cuota.». Vuelve a la normalidad con `curl -X POST localhost:9095/_fake/fail -d '{}'`. Con `curl -X POST localhost:9095/_fake/delay -d '{"seconds":40}'` la llamada pasa el tiempo máximo (`AI_TIMEOUT`, 30 s) y dice que el proveedor tardó demasiado.

## Paso 5 · Uso y presupuesto

1. Pestaña **Uso**: el total del mes en dinero y las llamadas por **Proveedor**, **Modelo**, **Función** o **Persona**, con tokens de entrada y salida. Las fallidas del paso 4.6 cuentan como fallidas, sin costo.
2. Con los precios del paso 2 cada llamada cuesta unos centavos: tras unas pocas, el presupuesto de US$ 1 llega al 80 % y luego al 100 %. Al llegar, las acciones de IA responden «Se alcanzó el presupuesto de IA del mes…» hasta que lo subas o empiece el mes siguiente. Guardar los ajustes vuelve a avisar en el próximo umbral.
3. Con **Llamadas por persona por día** en `1`, la segunda acción del día responde «Llegaste al límite de IA de hoy.».
4. **IA encendida** apagada: el botón **IA** y **Resumir** desaparecen para todos.

## Paso 6 · Clasificar con IA en una regla

1. En **Funciones y límites** elige `fake-chat · IA falsa` también para **Clasificar (reglas)** y guarda.
2. La IA solo elige etiquetas que la empresa ya usa: abre la conversación de José y ponle la etiqueta «envios».
3. Menú **Automatizaciones** → **Nueva regla**: evento **Llega un mensaje**, condición **Texto del mensaje** contiene «pedido», acción **Clasificar con IA**. Guárdala y actívala.
4. Manda otro mensaje:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"José Pérez","text":"¿Y mi pedido?"}'
   ```
5. En unos segundos la conversación tiene prioridad **Alta** y conserva sus etiquetas; el hilo lo muestra como actividad de la regla. El proveedor falso propone además una etiqueta que no existe, y omni la descarta.
6. El **Historial** de la regla dice «Clasificar con IA: en curso» mientras espera y después «hecho». Sin modelo para clasificar dice «no se pudo (la IA no tiene un modelo para clasificar)», y con el presupuesto agotado, «se alcanzó el presupuesto de IA del mes». En **Uso**, la función **Clasificar** cuenta estas llamadas, sin persona.

## Paso 7 · El asistente que responde a los clientes

Está en su propia guía: [Asistente de IA](./ASSISTANT.md) (spec 0048).

## Paso 8 · Transcribir audios

Spec 0054. Necesita los adjuntos funcionando: sigue el paso 0 de la [guía de adjuntos](../attachments/README.md) (`make dev` ya trae el bucket local).

1. Pestaña **Modelos** → **Agregar modelo**: proveedor «IA falsa», modelo `fake-whisper`, uso **Audio (transcripción)**, precio `0,006` por minuto. Las casillas de tokens desaparecen: el audio se cobra por minuto. La fila dice «US$ 0,006 por minuto».
2. Pestaña **Funciones y límites**: elige `fake-whisper · IA falsa` en **Transcribir audios**. Aparece **Transcribir solos los audios de los clientes**: déjala apagada por ahora y **Guardar**.
3. Un cliente manda un audio por el WhatsApp falso:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","file":"audio"}'
   ```
   Bajo el reproductor aparece **Transcribir**. Púlsalo: dice «Transcribiendo…» y en un momento muestra «Transcripción: N bytes» (el proveedor falso responde con el tamaño del archivo).
4. Vuelve a **Funciones y límites**, marca **Transcribir solos los audios de los clientes** y **Guardar**. Manda otro audio con el mismo `curl`: llega ya transcrito, sin botón. Un audio que envía el equipo nunca se transcribe solo.
5. Prueba un error: con el proveedor falso fallando
   ```bash
   curl -X POST localhost:9095/_fake/fail -d '{"status":402,"code":"insufficient_quota"}'
   ```
   manda un audio: bajo él aparece «No se pudo transcribir: el proveedor no tiene saldo o cuota.» con **Reintentar**. Quita el fallo (`curl -X POST localhost:9095/_fake/fail -d 'null'`) y pulsa **Reintentar**.
6. Pestaña **Uso**: agrupa por **Función**; «Transcribir» aparece con su costo y la columna **Minutos de audio**.

Con una cuenta real sirven `whisper-1` o `gpt-4o-mini-transcribe` de OpenAI y `whisper-large-v3` de Groq. El audio va entero al proveedor: no transcribas automáticamente si tus clientes no esperan que su voz salga de omni.

## Paso 9 · Leer imágenes, buscar y el contexto de la IA

Spec 0054, segunda parte. Sigue al paso 8.

1. Pestaña **Modelos** → **Agregar modelo**: proveedor «IA falsa», modelo `fake-vision`, uso **Texto**, marca **También lee imágenes (visión)**, entrada `1` y salida `2`. La fila dice «Texto · Visión».
2. **Funciones y límites**: elige `fake-vision · IA falsa` en **Leer imágenes** (solo aparecen los modelos con visión), marca **Leer solas las imágenes de los clientes** y **Guardar**.
3. El cliente manda una imagen:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","file":"image"}'
   ```
   Bajo la imagen aparece «Leyendo la imagen…» y luego **Texto de la imagen** con «Imagen de prueba» y su tamaño. Con lo automático apagado se usa el botón **Leer imagen**.
4. Buscar: en **Buscar** escribe `prueba` (o una palabra de un audio transcrito): aparece la conversación, por el archivo.
5. **Resumir** la conversación: el resumen ya cuenta con lo que dicen los audios y las imágenes, como texto del cliente.
6. Asistente (si lo activaste en la [guía del asistente](./ASSISTANT.md)): un cliente nuevo manda solo una nota de voz. Con la transcripción automática encendida, el asistente espera hasta un minuto a que esté lista y responde a lo que se dijo; sin ella, pasa la conversación a las personas como antes.

Con una cuenta real, un modelo con visión es por ejemplo `gpt-4o-mini` en OpenAI o `claude-3-5-sonnet` en Anthropic. DeepSeek no lee imágenes. La imagen se cobra por tokens, como el resto del texto.

## Paso 10 · Tono del cliente y prioridad automática

Spec 0058. Sigue al paso 9, con el WhatsApp falso y la IA falsa.

1. **Funciones y límites**: en **Leer el tono del cliente** puedes dejar **Sin modelo**: usa el de **Clasificar** y, si tampoco hay, el de **Sugerir respuestas**. Con alguno elegido aparecen las casillas **Leer solo el tono de los clientes** y, debajo, **Subir la prioridad si el cliente está molesto o tiene urgencia**. Márcalas y **Guardar**.
2. El cliente manda tres mensajes seguidos:
   ```bash
   for t in "Estoy muy molesto" "Nadie me responde" "Es terrible"; do
     curl -X POST localhost:9099/_fake/inbound -d "{\"from\":\"5491155550002\",\"name\":\"Ana\",\"text\":\"$t\"}"
   done
   ```
3. Unos 20 segundos después: la fila muestra **Molesto**, la prioridad pasa a **Alta** y en **Uso** aparece una sola llamada de la función **Tono**. En la conversación, bajo el nombre, se lee «Tono del cliente: Molesto. El cliente está molesto» y en el historial «La IA subió la prioridad de Sin prioridad a Alta por el tono del cliente».
4. Baja la prioridad a **Media** a mano y manda «Sigo molesto»: se vuelve a leer, pero la prioridad queda en Media, la tuya.
5. Manda «Es urgente»: la marca pasa a **Urgente** y la prioridad sube a **Urgente**.
6. Manda «Muchas gracias»: la marca desaparece y la prioridad no baja.
7. El filtro **Molestos o urgentes** de la lista muestra solo las abiertas con el cliente molesto o con urgencia.

8. **Regla por el tono** (spec 0075): en **Ajustes → Reglas → Nueva regla** elige el evento **La IA lee otro tono del cliente**, la condición **Tono del cliente es una de Molesto, Urgente** y la acción **Agregar etiqueta** `molesto`. Guarda y enciéndela. Repite los pasos 2 a 5 con otro número: la conversación recibe la etiqueta con la primera lectura molesta, no otra vez con «Sigo molesto», y la regla vuelve a actuar cuando pasa a **Urgente**. En el historial de la regla se ve cada vez que actuó.
9. (Spec 0076) En **Informes → Tono**, con el rango de hoy: **Leídas por la IA** cuenta la conversación de Ana, **Prioridades subidas** muestra 2 (Alta y Urgente) y la tabla la pone en **Positivo** (su último tono). Responde a otra conversación sin leer y verás su primera respuesta media en **Sin leer**.

La IA falsa decide por palabras de la última línea («molesto», «terrible», «urgente», «gracias»). Con un modelo real, el motivo sale en el idioma en que escribe el cliente. Solo se envían al proveedor los últimos 10 mensajes del cliente (hasta 4000 caracteres), nunca los del equipo ni las notas.

## Qué falta (llega después)

- Base de conocimiento con búsqueda por significado y el copiloto que responde con ella (spec 0041): por eso ya se puede elegir un modelo de **Embeddings**.
