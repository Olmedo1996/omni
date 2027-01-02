# Base de conocimiento: cómo probarla en local

> Estado en omni: spec 0041, partes 1 a 3. Sin flag. **Automatización e IA → Conocimiento** la ven todos; la cambian administradores y supervisores. La IA la usa en **Sugerir respuesta** y en el **Copiloto** de cada conversación.

Qué trae:

- **Artículos** escritos en omni, **preguntas frecuentes** con su respuesta **páginas web** que omni lee (solo el texto principal, sin menús ni pie) y **PDF** de los que omni guarda el texto (hasta 10 MB y 500 páginas; sin OCR). Un artículo o una pregunta puede quedar en **borrador**: no aparece en las búsquedas ni en las sugerencias.
- Omni corta cada fuente en fragmentos y, si la empresa eligió un **modelo de embeddings** en Ajustes de IA, calcula sus embeddings en segundo plano. La lista muestra cuántos fragmentos ya los tienen.
- **Probar la búsqueda**: encuentra por palabras y, con embeddings, también por significado («despacho» encuentra el artículo de «envíos»).
- **Sugerir respuesta** lee lo que la base dice sobre la última pregunta del cliente y muestra debajo de la propuesta las **Fuentes** que usó; una página es un enlace.
- **Copiloto**, en el panel derecho de la conversación: un chat con la IA sobre esa conversación y la base. Responde con sus fuentes, **Usar** lleva la respuesta al cuadro de respuesta (no envía nada) y **Nuevo chat** empieza de cero. Cada persona ve solo su chat; se guardan las últimas 20 entradas, 30 días.
- **Crear FAQ con IA**, en una conversación resuelta: la IA propone una pregunta y su respuesta, la revisas y la guardas como pregunta frecuente.
- **Centro de ayuda público** con los artículos y preguntas que marques: tiene su propia guía, [Centro de ayuda](./HELP_CENTER.md) (spec 0049).

## Paso 0 · Preparar

1. Sigue el [paso 0 de la guía de IA](../ai/README.md): `AI_ALLOW_PRIVATE_NETWORK=true` en `.env`, `make ai-fake` en otra terminal y una conversación de WhatsApp con el Meta falso. Con esa variable omni también puede leer páginas de direcciones locales.
2. `make dev` como siempre (aplica la migración nueva: la extensión `vector` ya viene en la imagen de PostgreSQL de omni).
3. Una página para leer, en otra terminal:
   ```bash
   mkdir -p /tmp/tienda && cat > /tmp/tienda/devoluciones.html <<'HTML'
   <html><head><title>Devoluciones</title></head><body><nav>Inicio</nav>
   <main><h1>Devoluciones</h1><p>Podés devolver un producto dentro de los 30 días con el ticket.</p></main></body></html>
   HTML
   python3 -m http.server 8765 --directory /tmp/tienda
   ```

## Paso 1 · Proveedor y modelos

1. **Automatización e IA → Asistente y modelos**: agrega el proveedor «IA falsa» como en la guía de IA (pasos 1 y 2), con el modelo `fake-chat` de uso **Texto**.
2. Agrega otro modelo: `fake-embedding`, uso **Embeddings**, entrada `0.02`.
3. **Funciones y límites**: `fake-chat` para **Sugerir respuestas** y `fake-embedding` para **Embeddings**. **Guardar**. El **Copiloto** puede tener su propio modelo; sin él usa el de Sugerir respuestas.

## Paso 2 · Escribir la base

1. **Automatización e IA → Conocimiento**. Arriba dice «Las búsquedas también encuentran por significado.» (sin modelo de embeddings diría que solo por palabras, con un enlace a Ajustes de IA).
2. **Nuevo artículo**: título «Envíos», texto «Enviamos a todo el país en 48 horas. El envío es gratis desde 50 dólares.», **Publicar ahora** marcado. **Guardar**. En unos segundos la fila pasa de «Sin embeddings aún» a «Lista para la IA».
3. Pestaña **Preguntas frecuentes** → **Nueva pregunta**: «¿Qué hago si mi pedido no llegó?», respuesta «Escribinos con el número de pedido y lo rastreamos.». **Guardar**.
4. Otra pregunta, «¿Tienen garantía?», con **Publicar ahora** desmarcado: queda en **Borrador**.
5. Pestaña **Páginas web** → **Agregar página**: `http://127.0.0.1:8765/devoluciones.html`. La fila dice «Leyendo…» y pasa a **Lista** con el título de la página. Con una dirección que no existe (`http://127.0.0.1:8765/no.html`) queda «No se pudo leer: La página no existe.»; **Volver a leer** lo intenta otra vez.

## Paso 3 · Buscar

1. En **Probar la búsqueda** escribe «cuánto demora el despacho» y **Buscar**: aparece «Envíos», marcado **por significado** (el proveedor falso trata «despacho» como «envío»).
2. «devolver» encuentra la página **por palabras**. «garantía» no encuentra nada: es un borrador.
3. Edita «Envíos» (cambia 48 por 24 horas): la lista vuelve a mostrar los embeddings en curso y luego lista. **Pasar a borrador** (el ícono del ojo) lo saca de las búsquedas.

## Paso 3b · Subir un PDF

1. **Automatización e IA → Conocimiento → PDF → Subir PDF**. Elige un PDF con texto (un manual o una lista de precios), deja el título vacío y **Subir**.
2. La fila aparece **Publicado**, con el título tomado del nombre del archivo y el nombre debajo. Omni guarda el texto, no el archivo.
3. En **Probar la búsqueda** escribe una frase del PDF: aparece entre los resultados.
4. **Reemplazar PDF** en la fila: sube otra versión del archivo y la búsqueda encuentra el texto nuevo.
5. Prueba un PDF escaneado (sin texto), uno con contraseña o un archivo de más de 10 MB: cada uno se rechaza con su motivo.

## Paso 4 · Sugerir respuesta con fuentes

1. Manda al Meta falso una pregunta del cliente:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"José Pérez","text":"Mi pedido no llegó, ¿qué hago?"}'
   ```
2. Abre la conversación, **Tomar y responder**, botón **IA** → **Sugerir respuesta**. Debajo de la propuesta aparece **Fuentes: ¿Qué hago si mi pedido no llegó?**.
3. En **Automatización e IA → Asistente y modelos → Uso**, la función **Embeddings** suma las llamadas de los fragmentos y de las preguntas.

## Paso 5 · Copiloto

1. En la misma conversación, el panel derecho muestra **Copiloto** con «Hecho por IA: revísalo antes de usarlo.» y tres propuestas: **Resumen**, **Sugerir respuesta** y **Buscar en la base**.
2. **Sugerir respuesta**: el proveedor falso contesta «Copilot: Sugiere una respuesta para el cliente. (from ¿Qué hago si mi pedido no llegó?)» y debajo aparece **Fuentes: ¿Qué hago si mi pedido no llegó?**.
3. **Usar**: el cuadro de respuesta muestra la propuesta con **Usar**, **Insertar debajo** o **Descartar**, como el menú IA. Nada se envía solo.
4. Escribe otra pregunta («¿Y si no tiene el número de pedido?») y **Preguntar** (o Enter). Recarga la página: el chat sigue ahí. Entra con otra persona en la misma conversación: su copiloto está vacío.
5. **Nuevo chat** borra tu chat de esa conversación.
6. En **Automatización e IA → Asistente y modelos → Uso** aparece la función **Copiloto** con su costo.

## Paso 6 · FAQ desde una conversación

1. Resuelve la conversación. Como administrador o supervisor aparece **Crear FAQ con IA** arriba, junto a **Resumir**.
2. La IA propone la pregunta (el proveedor falso usa la primera línea del cliente) y una respuesta. Cámbialas si quieres, deja **Publicarla ya** marcado y **Guardar FAQ**.
3. **Automatización e IA → Conocimiento → Preguntas frecuentes** la muestra. Un agente no ve el botón.

## Paso 7 · Permisos y aislamiento

1. Entra como un agente: ve **Conocimiento** con lo publicado, sin botones para cambiarlo, y puede probar la búsqueda y usar el copiloto.
2. Otra empresa no ve nada de esta base: ni la lista, ni la búsqueda, ni las fuentes de sus sugerencias, ni el copiloto de esta conversación.

## Pruebas automáticas

- `go test ./internal/modules/knowledge/...`: fragmentado, mezcla de resultados, búsqueda por palabras, lectura de páginas y de PDF (roto, cifrado, sin texto, demasiado grande o largo).
- `OMNI_TEST_PG_URL=… go test -tags integration -run 'TestKnowledge|TestCopilot' ./internal/bootstrap/`: de punta a punta con el proveedor falso, el copiloto incluido (reintentos, dos pedidos iguales a la vez, 20 entradas, nuevo chat, FAQ).
- `npx vitest run src/modules/knowledge src/modules/conversations/presentation/components/composer-copilot.test.tsx` en `web/apps/dashboard`, y los E2E `e2e/knowledge.spec.ts` y `e2e/ai.spec.ts` en el CI.
