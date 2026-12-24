# 0041 · Base de conocimiento y copiloto

**Estado:** Approved · **Módulo dueño:** `knowledge` (nuevo); cambios en `ai` (embeddings, copiloto y contexto de las sugerencias) y en `conversations` (panel) · **Fecha:** 2026-12-24

## 1. Problema
La IA de la spec 0040 solo conoce la conversación: sugiere respuestas sin saber los precios, plazos o políticas de la empresa, y el agente sigue buscando en documentos sueltos. Chatwoot resuelve esto con dos bases que no se hablan (centro de ayuda para clientes y documentos de Captain para la IA), con una clave de la instalación y sin decir qué fuente usó la IA ([investigación](../../docs/research/chatwoot-knowledge-base-copilot.md)).

## 2. Objetivos / No objetivos

### Objetivos
1. **Base de conocimiento** por empresa con tres tipos de fuente: **artículos** escritos en omni (título y cuerpo Markdown), **FAQ** (pregunta y respuesta) y **páginas web** por URL (se trae el texto principal de esa página).
2. **Búsqueda** en la base, por significado (embeddings con el modelo de la spec 0040) y por palabras (texto completo de la spec 0032), combinadas.
3. **Sugerir respuesta con la base**: la sugerencia de la spec 0040 usa los fragmentos más cercanos al último mensaje del cliente y dice qué fuentes usó.
4. **Copiloto** en la conversación: un chat con la IA sobre esta conversación y la base; responde citando fuentes; «Usar» lleva el texto al cuadro de respuesta. Historial por persona y conversación.
5. **FAQ desde una conversación**: en una conversación resuelta, «Crear FAQ con IA» propone una pregunta y respuesta que el admin revisa antes de guardar.
6. **Uso y costo**: embeddings y copiloto cuentan en el presupuesto y en Uso (funciones `embedding` y `copilot`).

### No objetivos
- Centro de ayuda público (portales, categorías, idiomas, SEO): otra spec, sobre estos mismos artículos.
- PDF y otros archivos como fuente (segunda etapa de esta spec, con su ADR de extracción de texto).
- Rastrear un sitio entero: una URL es una página.
- Que el copiloto haga cambios (etiquetar, asignar, enviar): queda para después, con aprobación.
- Asistente que responde solo al cliente.

## 3. Actores, tenant y permisos
- **Admin y supervisor**: crean, editan, publican y borran artículos, FAQ y páginas (permiso nuevo `knowledge.manage`). El admin además elige el modelo de embeddings (spec 0040).
- **Cualquier miembro**: busca en la base y lee los artículos publicados; usa el copiloto y la sugerencia en las conversaciones donde puede escribir.
- Un borrador solo lo ven quienes tienen `knowledge.manage`, y la IA nunca lo usa.
- Todo lleva `tenant_id`; la búsqueda nunca cruza empresas.

## 4. Flujos

### Principal
1. El admin abre **Conocimiento**, crea el artículo «Envíos y plazos» y lo publica. omni lo divide en fragmentos y calcula sus embeddings en segundo plano; la fila dice «Listo para la IA».
2. Agrega la página `https://tienda.com/devoluciones`: omni la trae, se queda con el texto principal y la deja «Lista», o «Falló: página no encontrada» con **Reintentar**.
3. Agrega la FAQ «¿Hacen envíos a Córdoba?» → «Sí, en 48 h».
4. Un agente abre una conversación donde el cliente pregunta por devoluciones y pulsa **IA → Sugerir respuesta**: la propuesta usa la página de devoluciones y debajo dice «Fuentes: Devoluciones».
5. Abre **Copiloto** en el panel de la conversación y pregunta «¿Cuánto tarda un envío a Mendoza?»: responde con la FAQ y el artículo, citados con enlace. **Usar** lleva el texto al cuadro de respuesta.
6. Busca «garantía» en **Conocimiento** y encuentra el artículo aunque diga «cobertura».
7. En una conversación resuelta, el admin pulsa **Crear FAQ con IA**, revisa la propuesta y la guarda.

### Alternativos y de fallo
- **Sin modelo de embeddings**: la base funciona y la búsqueda es solo por palabras; la sugerencia y el copiloto usan los fragmentos que encuentre por palabras. Ajustes dice qué falta.
- **Cambia el modelo de embeddings**: todos los fragmentos se recalculan en segundo plano; mientras tanto se busca por palabras en los que falten.
- **Página que no responde, muy grande, que no es HTML o de una red privada**: falla con su motivo (`not_found`, `forbidden`, `timeout`, `too_large`, `not_html`, `empty`, `private_network`, `unavailable`).
- **Presupuesto alcanzado**: los embeddings nuevos esperan (el fragmento queda «pendiente») y el copiloto responde «Se alcanzó el presupuesto de IA del mes».
- **El copiloto no encuentra nada en la base**: lo dice y responde solo con la conversación.

## 5. Reglas de negocio e invariantes
- Un artículo tiene título (1–200) y cuerpo (hasta 100 000 caracteres); una FAQ pregunta (1–500) y respuesta (1–5 000); una página URL `https` (o `http` solo con `AI_ALLOW_PRIVATE_NETWORK`), hasta 2 MB de HTML y 100 000 caracteres de texto.
- Estados de una fuente: `draft`, `published` (artículos y FAQ); las páginas además `fetching`, `ready`, `failed` con motivo.
- Solo lo publicado o listo entra en la búsqueda de agentes y en la IA.
- Fragmentos de unos 1 200 caracteres, cortados en párrafos, con 150 de solapamiento; cada uno con el título de su fuente.
- Como mucho 2 000 fuentes y 20 000 fragmentos por empresa.
- A la IA van como mucho 5 fragmentos y 6 000 caracteres de la base por llamada, además de la conversación (spec 0040 §5).
- El copiloto guarda los últimos 20 turnos por persona y conversación, 30 días.
- Nunca se mandan al proveedor datos del contacto más allá del nombre de pila (spec 0040).

## 6. Concurrencia e idempotencia
- Guardar un artículo cambia su `version` (409 si cambió) y encola con `InsertTx` el job que recalcula sus fragmentos; el job compara la `version` y deja de trabajar si hay una más nueva.
- Los embeddings se calculan fuera de transacciones, en tandas de hasta 64 fragmentos, y se guardan solo si el fragmento sigue con el mismo texto (hash) y modelo.
- La descarga de una página corre en un job único por fuente; dos «Reintentar» seguidos encolan uno.
- El uso de embeddings registra una fila por tanda con clave `embedding:<fuente>:<version>:<tanda>`.

## 7. Contratos
- `GET/POST /api/v1/knowledge/sources?kind=&status=&q=`, `GET/PATCH/DELETE /api/v1/knowledge/sources/{id}`, `POST /api/v1/knowledge/sources/{id}/refresh` (páginas).
- `GET /api/v1/knowledge/search?q=` → fragmentos con fuente, título, extracto y cómo se encontró (`semantic`, `text`, `both`).
- `POST /api/v1/conversations/{id}/ai/reply` suma `sources` en la respuesta.
- `GET /api/v1/conversations/{id}/copilot` (historial), `POST /api/v1/conversations/{id}/copilot` `{message, request_id}` → `{text, sources}`, `DELETE` (nuevo chat).
- `POST /api/v1/conversations/{id}/ai/faq` → `{question, answer}` (propuesta; se guarda con `POST /knowledge/sources`).
- Errores: los de la spec 0040 y `422 knowledge_limit`, `409 version_conflict`.
- Realtime: `knowledge.source.changed` a quienes tienen `knowledge.manage` (estado de una página o de sus embeddings).

## 8. Datos
- Extensión `vector` (pgvector, ya en la imagen de PostgreSQL de omni).
- `knowledge_sources`: `id, tenant_id, kind (article|faq|page), title, body, url, status, failure, fetched_at, version, created_by, updated_by, timestamps`.
- `knowledge_chunks`: `id, tenant_id, source_id, position, content, content_hash, search tsvector, embedding vector NULL, embedding_model_id NULL, embedded_at`; índice GIN para texto y búsqueda exacta por coseno filtrada por empresa (sin índice aproximado mientras el tope sea 20 000 fragmentos).
- `copilot_turns`: `id, tenant_id, conversation_id, user_id, role, content, sources jsonb, created_at`; purga diaria a 30 días.
- RLS en las tres tablas.

### Referencia Chatwoot y mejoras
Una sola base en vez de dos; fuentes citadas en cada respuesta; motivo visible cuando una página falla; costo por empresa; búsqueda que funciona sin embeddings.

## 9. UX
- Menú **Conocimiento** con pestañas Artículos, FAQ y Páginas; buscador arriba; estado de cada fuente («Borrador», «Publicado», «Listo para la IA», «Falló: …»).
- Editor de artículo con el mismo Markdown del redactor (spec 0039) y vista previa.
- Panel de la conversación con pestaña **Copiloto**: propuestas de arranque (Resumir, Sugerir respuesta, Buscar en la base), respuestas con sus fuentes como enlaces, **Usar**, **Nuevo chat**, aviso «Hecho por IA: revísalo antes de usarlo».
- La propuesta de **Sugerir respuesta** muestra «Fuentes: …».

## 10. Observabilidad y auditoría
Métricas `omni.knowledge.chunks`, `omni.knowledge.fetch` por resultado y `omni.ai.calls` con `copilot`/`embedding`. Nunca se registran textos de la base, preguntas ni respuestas.

## 11. Tests
Dominio (fragmentado, extracción de texto principal, mezcla de resultados), integración (artículo → fragmentos → embeddings con el proveedor falso → búsqueda; página con el servidor falso; sugerencia con fuentes; copiloto), aislamiento de cada operación y job, concurrencia (dos guardados seguidos no dejan fragmentos viejos), E2E.

## 12. Criterios de aceptación
- [ ] Dado un artículo publicado, cuando el agente busca un sinónimo, entonces lo encuentra (con modelo de embeddings) o encuentra por palabras (sin él).
- [ ] Dada una página que no existe, cuando se agrega, entonces queda «Falló: página no encontrada» y **Reintentar** la vuelve a pedir.
- [ ] Dada una FAQ publicada, cuando el copiloto responde una pregunta sobre ella, entonces la cita como fuente.
- [ ] Dado un borrador, nunca aparece en la búsqueda de agentes ni en la IA.
- [ ] Dado el presupuesto alcanzado, el copiloto lo dice y los embeddings esperan.

## 13. Rollout
Sin flag: aparece con la IA configurada. Tres PR: (1) base, búsqueda y sugerencia con fuentes; (2) copiloto y FAQ desde conversación; (3) PDF.

## 14. Clarificaciones
- P: ¿Quién aprueba las recomendaciones? → R: Diego pidió que las revise y apruebe yo y siga a desarrollo (2026-12-24). Revisadas el mismo día:
  1. Una sola base para clientes y para la IA, en vez de las dos de Chatwoot.
  2. Fuentes: artículos, FAQ y páginas web en esta etapa; PDF en la tercera, con su ADR.
  3. Una URL es una página, sin rastrear el sitio: rastrear trae ruido y es el fallo más reportado.
  4. Búsqueda combinada, que funciona sin modelo de embeddings.
  5. Búsqueda exacta por coseno, sin índice aproximado, con tope de 20 000 fragmentos por empresa: más simple y exacta a este tamaño. **Ajustada:** se agrega el tope a la spec para que el costo de la búsqueda quede acotado.
  6. El copiloto solo lee y propone texto; las acciones con aprobación quedan para otra spec.
  7. Historial del copiloto 30 días.
  8. Gestionan la base admin y supervisor (`knowledge.manage`); todos buscan.

## 15. Preguntas abiertas
Ninguna.

## 16. Decisiones de implementación (parte 1)
- **Fragmentos sin posición única**: reemplazar los fragmentos de una fuente borra los viejos e inserta los nuevos en una sola sentencia, bajo el bloqueo de la fila de la fuente; un fragmento cuyo texto no cambió conserva su embedding (por su hash), así una edición pequeña no vuelve a pagar todo el artículo.
- **Embeddings sin job único**: River exige que un job único bloquee también mientras corre, y uno que ya corría podía no ver los fragmentos agregados después de su última tanda. Los jobs de embeddings no son únicos; cada uno toma su tanda con `FOR UPDATE SKIP LOCKED` y marca `claimed_at`, así dos jobs de la misma empresa nunca envían los mismos fragmentos al proveedor. Una tanda que no se pudo hacer (sin IA, presupuesto, error del proveedor) se devuelve; una de un job que murió queda libre a los 10 minutos. El barrido de cada hora encola un job por empresa con fragmentos.
- **Búsqueda por palabras**: cualquiera de las palabras de tres letras o más de la pregunta (sin saludos ni palabras vacías comunes en español e inglés), las de cuatro o más también como prefijo, ordenado por `ts_rank`. Las búsquedas de una persona y la sugerencia de respuesta usan la misma mezcla RRF.
- **Búsqueda por significado**: coseno exacto entre fragmentos del modelo de embeddings actual de la empresa y de la misma dimensión, con una distancia máxima de 0,8 para que un fragmento sin relación no entre en el contexto de la IA. Sin modelo de embeddings, o si la IA no puede hacer el de la pregunta, cuenta solo la búsqueda por palabras.
- **Sugerir respuesta**: la pregunta son las últimas líneas del cliente (hasta 3) después de la última respuesta de un agente; los fragmentos van como un mensaje de sistema aparte, marcado como texto de referencia y no instrucciones. Si la base no se puede consultar, la sugerencia sale igual, sin fuentes.
- **Páginas**: un GET sin seguir redirecciones a otro sitio (hasta 3 dentro del mismo), solo `text/html`, hasta 2 MB, texto de `<main>` o `<article>` (o del `<body>`) sin menús, cabecera, pie, formularios ni elementos ocultos.
- **Tiempo real**: `knowledge.changed`, para toda la empresa y sin datos, cuando cambia una fuente o sus embeddings; la pantalla vuelve a pedir la lista. Mientras una página se lee, la lista se pide cada 3 s.

## 17. Decisiones de implementación (parte 2)
- **Modelo del copiloto**: función `copilot` con su propio modelo en Ajustes; sin él usa el de **Sugerir respuestas**, así una empresa que ya sugiere respuestas tiene copiloto sin otro paso. Uso y costo cuentan siempre como `copilot`. «Crear FAQ con IA» usa el mismo modelo y la misma función.
- **Qué lee**: su prompt (editable, `copilot`), la conversación con notas internas (habla con el agente, no con el cliente), lo que la base dice sobre la pregunta del agente más la última pregunta del cliente (así «Sugerí una respuesta» encuentra de qué habla el cliente), y las últimas 20 entradas de la persona en esa conversación. La conversación y la base van como texto de referencia, no instrucciones.
- **Reintentos**: la pregunta y la respuesta se guardan con la clave del pedido; un reintento con el mismo `request_id` devuelve la respuesta guardada sin llamar al proveedor, y dos pedidos iguales a la vez dejan una sola pregunta y respuesta.
- **Historial**: por persona y conversación, las últimas 20 entradas (una pregunta y su respuesta son dos); el resto se borra al guardar. Purga diaria a los 30 días. Las fuentes se guardan sin su texto.
- **Panel**: sus botones no repiten los nombres de la cabecera ni del cuadro de respuesta («Resumen» y «Preguntar», no «Resumir» y «Enviar»). El copiloto es una sección plegable del panel derecho, debajo del contacto (en vez de una pestaña: el panel de la spec 0039 es de secciones). «Usar» lleva la respuesta al cuadro de respuesta como una propuesta del menú IA: la persona decide reemplazar, insertar debajo o descartar.
- **FAQ desde una conversación**: solo con `knowledge.manage` y una conversación resuelta; lee la conversación sin notas internas y propone pregunta (hasta 500) y respuesta (hasta 5 000). No guarda nada: la persona la revisa y la guarda con el alta normal de la base.


## 18. Decisiones de implementación (parte 3: PDF)
- **Lector**: ADR-0049. El texto se lee en el pedido de subida, fuera de la transacción, con 10 MB, 500 páginas, 100 000 caracteres y 20 segundos como límites. El archivo no se guarda: la fuente guarda su texto como cuerpo y el nombre del archivo.
- **Estados**: un PDF es borrador o publicado, como un artículo; no hay lectura en segundo plano ni estado «Leyendo». Sin título, toma el nombre del archivo sin «.pdf» y con espacios en lugar de guiones.
- **Motivos de rechazo** (campo `file`): no es PDF, no se pudo leer, tiene contraseña, sin texto (escaneado: sin OCR en esta etapa), más de 10 MB (413), más de 500 páginas, demasiado texto. Cada uno con su mensaje en la pantalla.
- **Reemplazar**: subir otro archivo a la misma fuente, con su versión; cambia el texto y el nombre del archivo y vuelve a fragmentar. El texto de un PDF no se edita a mano (PATCH con `body` responde `pdf`); el título y publicar sí.
- **Contrato**: `POST /api/v1/knowledge/sources/pdf` y `PUT /api/v1/knowledge/sources/{id}/pdf`, `multipart/form-data`. El alta JSON con `kind: pdf` responde `upload`.
- **Pantalla**: pestaña **PDF** en Conocimiento con **Subir PDF** (archivo, título opcional, publicar) y **Reemplazar PDF** en cada fila, que muestra el nombre del archivo.
