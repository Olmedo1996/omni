# Base de conocimiento: cómo probarla en local

> Estado en omni: spec 0041, parte 1. Sin flag. **Ajustes → Conocimiento** la ven todos; la cambian administradores y supervisores. La IA la usa en **Sugerir respuesta**.

Qué trae:

- **Artículos** escritos en omni, **preguntas frecuentes** con su respuesta y **páginas web** que omni lee (solo el texto principal, sin menús ni pie). Un artículo o una pregunta puede quedar en **borrador**: no aparece en las búsquedas ni en las sugerencias.
- Omni corta cada fuente en fragmentos y, si la empresa eligió un **modelo de embeddings** en Ajustes de IA, calcula sus embeddings en segundo plano. La lista muestra cuántos fragmentos ya los tienen.
- **Probar la búsqueda**: encuentra por palabras y, con embeddings, también por significado («despacho» encuentra el artículo de «envíos»).
- **Sugerir respuesta** lee lo que la base dice sobre la última pregunta del cliente y muestra debajo de la propuesta las **Fuentes** que usó; una página es un enlace.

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

1. **Ajustes → IA**: agrega el proveedor «IA falsa» como en la guía de IA (pasos 1 y 2), con el modelo `fake-chat` de uso **Texto**.
2. Agrega otro modelo: `fake-embedding`, uso **Embeddings**, entrada `0.02`.
3. **Funciones y límites**: `fake-chat` para **Sugerir respuestas** y `fake-embedding` para **Embeddings**. **Guardar**.

## Paso 2 · Escribir la base

1. **Ajustes → Conocimiento**. Arriba dice «Las búsquedas también encuentran por significado.» (sin modelo de embeddings diría que solo por palabras, con un enlace a Ajustes de IA).
2. **Nuevo artículo**: título «Envíos», texto «Enviamos a todo el país en 48 horas. El envío es gratis desde 50 dólares.», **Publicar ahora** marcado. **Guardar**. En unos segundos la fila pasa de «Sin embeddings aún» a «Lista para la IA».
3. Pestaña **Preguntas frecuentes** → **Nueva pregunta**: «¿Qué hago si mi pedido no llegó?», respuesta «Escribinos con el número de pedido y lo rastreamos.». **Guardar**.
4. Otra pregunta, «¿Tienen garantía?», con **Publicar ahora** desmarcado: queda en **Borrador**.
5. Pestaña **Páginas web** → **Agregar página**: `http://127.0.0.1:8765/devoluciones.html`. La fila dice «Leyendo…» y pasa a **Lista** con el título de la página. Con una dirección que no existe (`http://127.0.0.1:8765/no.html`) queda «No se pudo leer: La página no existe.»; **Volver a leer** lo intenta otra vez.

## Paso 3 · Buscar

1. En **Probar la búsqueda** escribe «cuánto demora el despacho» y **Buscar**: aparece «Envíos», marcado **por significado** (el proveedor falso trata «despacho» como «envío»).
2. «devolver» encuentra la página **por palabras**. «garantía» no encuentra nada: es un borrador.
3. Edita «Envíos» (cambia 48 por 24 horas): la lista vuelve a mostrar los embeddings en curso y luego lista. **Pasar a borrador** (el ícono del ojo) lo saca de las búsquedas.

## Paso 4 · Sugerir respuesta con fuentes

1. Manda al Meta falso una pregunta del cliente:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"José Pérez","text":"Mi pedido no llegó, ¿qué hago?"}'
   ```
2. Abre la conversación, **Tomar y responder**, botón **IA** → **Sugerir respuesta**. Debajo de la propuesta aparece **Fuentes: ¿Qué hago si mi pedido no llegó?**.
3. En **Ajustes → IA → Uso**, la función **Embeddings** suma las llamadas de los fragmentos y de las preguntas.

## Paso 5 · Permisos y aislamiento

1. Entra como un agente: ve **Conocimiento** con lo publicado, sin botones para cambiarlo, y puede probar la búsqueda.
2. Otra empresa no ve nada de esta base: ni la lista, ni la búsqueda, ni las fuentes de sus sugerencias.

## Pruebas automáticas

- `go test ./internal/modules/knowledge/...`: fragmentado, mezcla de resultados, búsqueda por palabras, lectura de páginas.
- `OMNI_TEST_PG_URL=… go test -tags integration -run TestKnowledge ./internal/bootstrap/`: de punta a punta con el proveedor falso.
- `npx vitest run src/modules/knowledge` en `web/apps/dashboard`, y el E2E `e2e/knowledge.spec.ts` en el CI.
