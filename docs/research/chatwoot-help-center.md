# Chatwoot: centro de ayuda público (Help Center)

Fuente: código de Chatwoot v4.21.0, solo comportamiento (`app/models/portal.rb`, `article.rb`, `category.rb`, `app/models/concerns/portal_password_protection.rb`, `app/controllers/public/api/v1/portals/*`, `config/routes.rb` rutas `hc/...`), leído el 2026-12-25. Nada de `enterprise/`.

## Qué hace
- **Portales**: una cuenta puede tener varios. Cada uno con nombre, `slug` único en toda la instalación, color, logo (claro y oscuro), enlace a la web, texto del pie, columnas del pie, redes sociales, diseño (`classic` o `documentation`), dominio propio opcional y archivado.
- **Idiomas**: el portal lista los idiomas permitidos, uno por defecto y otros como borrador. El idioma de un artículo es el de su categoría; los artículos se enlazan como traducciones entre sí.
- **Categorías** con nombre, `slug`, idioma, icono y posición; pueden tener subcategorías, categorías relacionadas y equivalentes en otros idiomas.
- **Artículos**: título, contenido (hasta 50 000 caracteres), borrador aparte del publicado, estados borrador, publicado y archivado, `slug` único en toda la instalación, autor, posición en su categoría, contador de vistas, `noindex` por artículo.
- **Páginas públicas** renderizadas en el servidor: `hc/:slug` (inicio), `hc/:slug/:locale` (inicio en un idioma), categorías, lista de artículos, artículo, búsqueda, `sitemap.xml` y el artículo en Markdown (`.md`).
- **Vistas** con un píxel de seguimiento (`articles/:slug.png`) y caché privada de 24 h para no contar dos veces al mismo navegador.
- **Búsqueda** de texto en los artículos publicados del idioma, 10 por página, marcada `noindex`.
- **Visibilidad**: pública o privada con contraseña (acceso por 7 días); un portal con contraseña no puede estar enlazado a una inbox.
- **Analítica** de terceros (GTM, GA4, Hotjar, Plausible, Amplitude, Clarity, Meta Pixel) validando el formato de cada id.
- **Widget**: una inbox de chat web enlazada a un portal muestra artículos dentro del widget.
- **SEO**: enlace canónico solo en páginas indexables, `noindex` del portal entero o por artículo, `sitemap.xml`.

## Problemas que se ven
- Los `slug` de portal y de artículo son únicos en **toda la instalación**: dos empresas no pueden tener un artículo `envios`, y el `slug` de una empresa revela que existe.
- El cambio de idioma busca el artículo por `slug` **sin filtrar por portal** (`Article.find_by(slug: params[:article_slug])` en `base_controller.rb`) antes de buscarlo en el portal: mira datos de otras cuentas para decidir el idioma.
- Lo que se escribe para clientes y lo que lee Captain son bases distintas (ver [chatwoot-knowledge-base-copilot.md](./chatwoot-knowledge-base-copilot.md)).
- No hay forma de que el lector diga si un artículo le sirvió: solo hay vistas.
- Las vistas con píxel cuentan bots y cualquier carga; no hay deduplicación del lado del servidor.

## Qué tomamos y qué cambiamos en omni
- Tomamos: páginas renderizadas en el servidor (rápidas, indexables, sin JavaScript), categorías con posición, `noindex` del centro o por artículo, `sitemap.xml`, búsqueda sin indexar, color y logo, modo oscuro.
- Cambiamos: **los artículos y FAQ son los de la base de conocimiento** (spec 0041): se marcan como públicos y los mismos textos sirven a clientes, agentes, copiloto y asistente.
- Cambiamos: los `slug` son **por empresa**; la dirección del centro lleva el `slug` de la empresa y nunca se busca nada fuera de ella.
- Cambiamos: «¿Te sirvió?» sí o no por artículo, y vistas contadas en el servidor, una por lector por día, sin cookies.
- Cambiamos: la búsqueda del centro usa la misma búsqueda por significado de la base cuando hay modelo de embeddings, con la de texto como respaldo.
- Más adelante: varios centros por empresa, idiomas y traducciones, dominio propio, contraseña y analítica de terceros.
