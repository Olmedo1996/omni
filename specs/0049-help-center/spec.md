# 0049 · Centro de ayuda público

**Estado:** Approved · **Módulo dueño:** knowledge · **Fecha:** 2026-12-25

## 1. Problema
Los artículos y FAQ de la base de conocimiento (spec 0041) solo los leen los agentes, el copiloto y el asistente de IA (spec 0048). El cliente que busca «¿hacen envíos?» no tiene dónde leerlo y escribe al chat, aunque la respuesta ya está escrita. Chatwoot tiene un centro de ayuda, pero con una base aparte de la de su IA, `slug` únicos en toda la instalación y sin forma de saber si un artículo sirvió ([investigación](../../docs/research/chatwoot-help-center.md)).

## 2. Objetivos / No objetivos
**Objetivos**
1. Un **centro de ayuda público por empresa**, en páginas renderizadas en el servidor: inicio, categoría, artículo, búsqueda y `sitemap.xml`. Rápidas, indexables y sin JavaScript obligatorio.
2. **Los mismos textos de la base**: un artículo o FAQ publicado se marca **Público** y aparece en el centro; las páginas web traídas y los PDF nunca son públicos.
3. **Categorías** (un nivel) con nombre, `slug`, descripción y orden, para artículos y FAQ.
4. **Apariencia**: nombre, texto de bienvenida, color, logo, enlace al sitio de la empresa y botón «Escribinos» que abre el chat web de una bandeja elegida.
5. **«¿Te sirvió?»** sí/no por artículo y **vistas** contadas en el servidor (una por lector por día, sin cookies), con los números en el panel.
6. **Búsqueda** del centro sobre los artículos públicos, por significado cuando hay modelo de embeddings y por texto como respaldo.

**No objetivos (por ahora)**
- Varios centros por empresa, idiomas y traducciones, dominio propio, contraseña, analítica de terceros, subcategorías.
- Artículos dentro del widget de chat (otra PR, sobre la misma API pública).
- Comentarios de lectores.

## 3. Actores, tenant y permisos
- **Admins y supervisores** (`knowledge.manage`, como la base) configuran el centro, crean categorías y marcan artículos como públicos.
- **Agentes** ven la dirección del centro y los números de cada artículo.
- **Visitantes anónimos** leen el centro de una empresa por su dirección; no ven nada de otra empresa ni nada no público. El `slug` de la empresa es la única entrada y todo se busca dentro de ella.
- Un centro **apagado** responde 404 en todas sus páginas, igual que un `slug` que no existe.

## 4. Flujos
### Principal
1. El admin abre **Conocimiento → Centro de ayuda**, lo enciende, elige el `slug` (por defecto, el de la empresa en minúsculas), nombre, bienvenida, color, logo y la bandeja de chat web del botón «Escribinos». Guarda.
2. Crea categorías y, al editar un artículo o FAQ publicado, elige su categoría y marca **Público**.
3. Un cliente entra a `https://<DOMAIN>/help/<slug>`: ve la búsqueda, las categorías con sus artículos y los más vistos. Abre un artículo, lo lee y pulsa **Sí, me sirvió** o **No**.
4. En el panel, cada artículo público muestra vistas de los últimos 30 días y el porcentaje de «me sirvió».

### Alternativos y de fallo
- Un artículo que deja de estar publicado, o deja de ser público, devuelve 404 en su dirección pública y sale del `sitemap.xml`.
- Cambiar el `slug` del centro deja la dirección vieja respondiendo con redirección 301 durante 90 días.
- Un artículo cuyo `slug` cambió redirige desde el anterior (se guarda el último).
- Búsqueda sin modelo de embeddings, con el presupuesto agotado o con el proveedor caído: busca por texto y no muestra error.
- Muchos votos o búsquedas desde la misma IP: 429 con un mensaje en la página.
- Sin bandeja de chat web elegida, no hay botón «Escribinos».

## 5. Reglas de negocio e invariantes
- `slug` del centro: 3 a 40 caracteres `a-z0-9-`, único en la instalación (es la dirección), sin palabras reservadas (`api`, `admin`, `static`, `assets`, `widget`, `help`).
- `slug` de categoría y de artículo: únicos **dentro de la empresa**; se generan del título y se pueden editar.
- Solo `article` y `faq` en estado `published` pueden ser públicos. Despublicar no borra la marca: al volver a publicar sigue siendo público.
- El contenido público pasa por goldmark y el sanitizador de la ADR-0046: sin scripts, `iframe`, formularios ni estilos. Los enlaces externos llevan `rel="noopener nofollow ugc"`.
- Una vista cuenta una vez por artículo, por lector y por día; el lector es un hash de IP y agente de usuario con una sal diaria que no se guarda. Los bots conocidos no cuentan.
- Un voto por lector, artículo y día; votar otra vez cambia el voto.
- Las páginas públicas nunca muestran autor, correo ni nada de los agentes.

## 6. Concurrencia e idempotencia
- Vistas y votos: `INSERT … ON CONFLICT (tenant_id, source_id, day, reader) DO UPDATE` sobre una tabla diaria; nada de leer y luego escribir.
- Totales: se calculan al leer, sumando los días (30 en el panel), sin contadores que se pisen.
- Cambio de `slug` del centro: único con `ON CONFLICT` → 409 `slug_taken`; la redirección vieja se guarda en la misma transacción.
- Guardar ajustes con `version` (409 `version_conflict`).

## 7. Contratos
**Panel (sesión)**
- `GET/PUT /api/v1/help-center`: ajustes (encendido, `slug`, nombre, bienvenida, color, logo, enlace al sitio, bandeja del botón, `noindex`, versión).
- `POST /api/v1/help-center/logo` (multipart, PNG/JPG/SVG saneado hasta 1 MB) y `DELETE`.
- `GET/POST /api/v1/knowledge/categories`, `PATCH/DELETE /api/v1/knowledge/categories/{id}`, `PUT /api/v1/knowledge/categories/order`.
- `PATCH /api/v1/knowledge/sources/{id}` acepta `public`, `category_id` y `slug`.
- `GET /api/v1/knowledge/sources/{id}/stats`: vistas y votos de los últimos 30 días.

**Público (sin sesión, HTML)**
- `GET /help/{slug}`, `/help/{slug}/c/{category}`, `/help/{slug}/a/{article}`, `/help/{slug}/search?q=`, `/help/{slug}/sitemap.xml`, `/help/{slug}/logo`.
- `POST /help/{slug}/a/{article}/vote` (formulario, `yes|no`, protegido con un token de la página; sin JavaScript vuelve al artículo).
- Cabeceras: CSP estricta sin scripts de terceros, `X-Robots-Tag: noindex` en la búsqueda y cuando el centro o el artículo lo piden, caché pública de 5 min con `ETag`.

**Realtime**: `knowledge.changed` (ya existe) al cambiar categorías o ajustes.

## 8. Datos
- `help_centers`: `tenant_id PK, enabled, slug UNIQUE, name, welcome, color, logo_attachment_id NULL, website_url, chat_inbox_id NULL, noindex, version, updated_by, updated_at`.
- `help_center_redirects`: `old_slug PK, tenant_id, expires_at` (90 días).
- `knowledge_categories`: `id, tenant_id, name, slug, description, position, timestamps`, `UNIQUE (tenant_id, slug)`.
- `knowledge_sources` gana `public boolean DEFAULT false`, `category_id NULL` (FK compuesta con la empresa, `ON DELETE SET NULL`), `slug`, `previous_slug`, con `UNIQUE (tenant_id, slug)` y `CHECK (NOT public OR kind IN ('article','faq'))`.
- `knowledge_daily_stats`: `tenant_id, source_id, day, reader (bytea 16), viewed boolean, vote smallint NULL`, PK `(tenant_id, source_id, day, reader)`; se guardan 13 meses.
- Todas con RLS por `tenant_id`. Las páginas públicas resuelven la empresa por el `slug` con una función `SECURITY DEFINER` que devuelve solo el `tenant_id` de un centro encendido, y siguen con el contexto de esa empresa.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (v4.21.0) | omni | Por qué cambia |
|---|---|---|---|
| Base | Portal con artículos propios, aparte de Captain | Los artículos y FAQ de la base de conocimiento, marcados públicos | Un texto, todos los lectores |
| Portales | Varios por cuenta | Uno por empresa | Suficiente para empezar; el modelo deja lugar a más |
| `slug` de artículo | Único en toda la instalación | Único por empresa | No revela otras empresas ni choca entre ellas |
| Idioma | Por categoría, con traducciones | Uno (el de la empresa) | Traducciones en otra spec |
| Vistas | Píxel con caché del navegador | Contadas en el servidor, una por lector por día, sin bots | Números creíbles |
| Opinión del lector | No hay | «¿Te sirvió?» sí/no | Saber qué artículo mejorar |
| Búsqueda | Texto | Por significado con respaldo de texto | Encuentra «envío» al buscar «mandan a domicilio» |
| Contraseña / dominio propio / analítica | Sí | Más adelante | Fuera del primer paso |

## 9. UX
- **Conocimiento → Centro de ayuda**: interruptor, dirección con **Copiar** y **Abrir**, apariencia con vista previa en vivo, bandeja del botón «Escribinos», «No indexar en buscadores».
- **Conocimiento → Categorías**: lista ordenable con arrastre y teclado, crear, renombrar, borrar (los artículos quedan sin categoría).
- **Editor de artículo/FAQ**: categoría, **Público** (solo si está publicado, con el motivo si no se puede), `slug` editable con la dirección final, y una tarjeta con vistas y «me sirvió» de 30 días.
- **Lista de la base**: chip **Público** y filtro por categoría.
- **Páginas públicas**: plantilla responsive, modo claro y oscuro según el sistema, foco visible, contraste AA, `lang` de la empresa, migas de pan, «Artículos relacionados» de la misma categoría, pie con el enlace al sitio y «Escribinos».
- Textos es/en; las pantallas del panel cargan a demanda.

## 10. Observabilidad y auditoría
- Métricas: `omni.help.page_views{page}`, `omni.help.searches{mode}`, `omni.help.votes{vote}`, `omni.help.rate_limited`.
- Logs sin la consulta de búsqueda ni la IP.
- Auditoría: cambios de ajustes, `slug` y visibilidad de artículos.

## 11. Tests
- Unitarios: validación de `slug`, saneado del Markdown público, hash del lector, rechazo de bots.
- Integración: encender, publicar, leer, buscar (por significado y por texto), votar, cambiar `slug` con redirección, despublicar → 404, centro apagado → 404.
- Concurrencia: muchas vistas y votos a la vez del mismo lector dan una fila y el último voto.
- Aislamiento: el `slug` de A nunca muestra artículos de B, ni con el `slug` de un artículo de B; operaciones, tablas y la función de resolución en la suite.
- E2E: configurar, marcar público, abrir el centro, buscar, votar y ver los números en el panel.

## 12. Criterios de aceptación
- [ ] Dado un artículo publicado y público, cuando un visitante abre el centro, entonces lo ve en su categoría y puede leerlo sin sesión.
- [ ] Un artículo no público, un borrador, una página web o un PDF nunca aparecen en el centro ni en el `sitemap.xml`.
- [ ] Con el `slug` de A y el `slug` de un artículo de B, la página responde 404.
- [ ] Diez cargas del mismo lector en un día cuentan una vista; un voto repetido cambia el voto.
- [ ] Sin modelo de embeddings la búsqueda funciona por texto.

## 13. Rollout
Sin flag: apagado por defecto. Migración compatible; las fuentes existentes quedan no públicas, con `slug` generado del título.

## 14. Clarificaciones
- P: ¿Quién aprueba las recomendaciones? → R: Diego pidió que las revise y apruebe yo y siga a desarrollo (2026-12-24). Revisadas el 2026-12-25:
  1. Un centro por empresa, en `https://<DOMAIN>/help/<slug>`, sin otro registro DNS. **Ajustada:** en el mismo dominio del panel y no en un subdominio propio, como el widget: el centro no ejecuta scripts de terceros, así que no necesita aislarse, y el autoalojado no pide otro registro DNS.
  2. Los textos son los de la base de conocimiento, marcados **Público**; páginas web y PDF nunca.
  3. Categorías de un nivel, con orden.
  4. Páginas renderizadas en el servidor con Go (`html/template`), sin JavaScript obligatorio.
  5. «¿Te sirvió?» y vistas en el servidor, una por lector por día, sin cookies.
  6. Búsqueda por significado con respaldo de texto, limitada por IP.
  7. `slug` del centro único en la instalación; los demás, por empresa; redirecciones al cambiarlos.
  8. Idiomas, dominio propio, contraseña y widget con artículos quedan para después.

## 15. Preguntas abiertas
Ninguna.
