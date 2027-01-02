# Centro de ayuda público: cómo probarlo en local

> Estado en omni: spec 0049. Sin flag y apagado por defecto. **Automatización e IA → Conocimiento → Centro de ayuda** lo ven todos; lo cambian administradores y supervisores.

Qué trae:

- Una página pública por empresa en `https://<DOMAIN>/help/<dirección>`, en el mismo dominio del panel y sin otro registro DNS: inicio con lo más leído y las categorías, página de cada categoría, de cada artículo, búsqueda y `sitemap.xml`. Se arma en el servidor y se lee sin JavaScript.
- Los textos son los de la base de conocimiento: un **artículo** o una **pregunta frecuente** publicada se marca **Mostrar en el centro de ayuda**. Las páginas web y los PDF nunca se muestran.
- **Categorías** de un nivel, con su orden (botones Subir y Bajar).
- **Apariencia**: nombre, bienvenida, color, logo (PNG, JPG o WebP de hasta 512 KB), enlace al sitio de la empresa y un botón **Escríbenos** que abre el chat web de la bandeja que elijas.
- **«¿Te sirvió este artículo?»** con Sí y No, y **lectores** contados en el servidor: una vez por lector por día, sin cookies, sin contar buscadores ni scripts. El editor del artículo muestra los números de los últimos 30 días.
- **Búsqueda**: por significado si la empresa tiene un modelo de embeddings, y por palabras si no o si el modelo falla.
- Cambiar la dirección del centro o de un artículo no rompe los enlaces viejos: la dirección anterior del centro redirige 90 días y la de un artículo, hasta que la use otro.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva). El panel de desarrollo (`pnpm dev`) ya manda `/help` a la API.
2. Para el botón **Escríbenos**, sigue la [guía del chat web](../webchat/README.md) hasta tener una bandeja de chat web, y agrega `http://localhost:5173` a sus **Sitios permitidos**: el centro de ayuda vive en el dominio del panel.
3. Para la búsqueda por significado, el [paso 1 de la guía de conocimiento](README.md#paso-1--proveedor-y-modelos) (IA falsa con `fake-embedding`). Sin eso busca por palabras.

## Paso 1 · Encender el centro

1. Entra como admin a **Automatización e IA → Conocimiento** y abre **Centro de ayuda →** (arriba, debajo del título).
2. Marca **Publicar el centro de ayuda**. La dirección propuesta es el nombre de la empresa en minúsculas; cámbiala si quieres (`api`, `admin`, `help`, `widget`, `www`, `static` y `assets` están reservadas).
3. Escribe una bienvenida, elige un color (la vista previa cambia en el momento) y, si hiciste el paso 0.2, la bandeja del botón **Escríbenos**. **Guardar**.
4. Aparecen **Copiar dirección**, **Abrir** y la sección **Logo**: sube una imagen y mira que se vea arriba en la página pública.
5. En **Categorías**, agrega «Envíos» y «Pagos», y usa las flechas para ordenarlas. Ese orden es el de la página.

## Paso 2 · Mostrar artículos

1. En **Artículos**, crea «¿Cuánto tarda el envío?» con un texto en Markdown (prueba `**negrita**`, una lista y un enlace) y publícalo.
2. Ábrelo con el lápiz. Debajo del texto está **Centro de ayuda**: marca **Mostrar en el centro de ayuda**, elige la categoría «Envíos» y **Guardar**. La dirección del artículo sale del título (`cuanto-tarda-el-envio`) y aparece el enlace a la página pública.
3. Crea otro como **borrador** y ábrelo: la casilla está apagada, porque solo un artículo publicado puede mostrarse.
4. En la lista, el artículo mostrado lleva el chip **Público**, y el filtro **Todas las categorías** deja ver solo los de una.

## Paso 3 · Leerlo como cliente

Abre la dirección en una ventana privada (sin sesión):

1. El inicio muestra el nombre, la bienvenida, el buscador y las categorías con sus artículos; cuando ya hay lectores, también **Lo más leído**.
2. Abre el artículo: migas de pan, el texto con su formato, **Artículos relacionados** de la misma categoría y «¿Te sirvió este artículo?». Toca **Sí**: vuelve al artículo con «¡Gracias por tu respuesta!». Votar otra vez cambia el voto, no suma otro.
3. Busca «envío» y, con embeddings, «cuándo me llega»: encuentra el artículo.
4. Con el botón **Escríbenos** se abre el chat web en la misma página.
5. `/help/<dirección>/sitemap.xml` lista el inicio, las categorías y los artículos mostrados; un borrador o una página web nunca aparecen.
6. Una dirección que no existe responde «No encontramos esta página» con código 404.

## Paso 4 · Los números

Vuelve al panel y abre el artículo: **Lectores** cuenta 1 y **Le sirvió** 100 % (1 sí · 0 no). Recargar la página pública el mismo día no suma lectores. Un `curl` tampoco cuenta: se toma como script.

## Paso 5 · Cambios de dirección y apagado

1. Cambia la dirección del artículo a `envios` y guarda. La dirección vieja redirige a la nueva (301).
2. Cambia la dirección del centro: la vieja redirige 90 días. Otra empresa no puede tomarla mientras tanto.
3. Desmarca **Mostrar en el centro de ayuda** en el artículo: su página responde 404. Apaga el centro: todas sus páginas responden 404.

## Qué mirar si algo falla

- **404 en todo el centro**: el centro está apagado o la dirección es otra (la vieja redirige solo si se cambió desde el panel).
- **No aparece el botón Escríbenos**: la bandeja no es de chat web, o el dominio del panel no está en sus sitios permitidos.
- **Muchas búsquedas seguidas dan «Demasiadas solicitudes»**: el límite es de 30 búsquedas, 120 páginas y 20 votos por minuto por IP.
- **Producción**: el proxy de `deploy/compose` ya manda `/help/*` a la API y deja la política de seguridad de esas páginas. Con un proxy propio, haz lo mismo (ver `Caddyfile.own-proxy`).

## Pruebas automáticas

- `go test ./internal/modules/knowledge/...`: direcciones, Markdown público saneado, lector del día, buscadores y scripts.
- `OMNI_TEST_PG_URL=… go test -tags integration -run TestHelpCenter ./internal/bootstrap/`: de punta a punta (encender, mostrar, leer, buscar por significado y por texto, votar, redirecciones, 404) y el aislamiento entre empresas en `tests/isolation`.
- `npx vitest run src/modules/knowledge` en `web/apps/dashboard`, y el E2E `e2e/help-center.spec.ts` en el CI.
