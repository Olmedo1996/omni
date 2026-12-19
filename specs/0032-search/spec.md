# 0032 · Búsqueda de conversaciones, mensajes y contactos

**Estado:** Approved · **Módulo dueño:** `search` (nuevo, solo lectura), con índices en `conversations` y `contacts` y web · **Fecha:** 2026-12-19

## 1. Problema

Hoy un agente solo puede filtrar la bandeja (estado, bandeja, equipo, etiqueta) y buscar contactos por nombre, email o teléfono en la lista de contactos. No puede encontrar «la conversación donde el cliente mandó el número de pedido 4412», ni ir directo a la conversación #1532, ni ver todo lo que habló alguien sin abrir su ficha.

Chatwoot tiene una búsqueda global, pero con fallas conocidas: consultas que recorren toda la cuenta y caen en tiempo agotado con volumen, un índice que la búsqueda de mensajes no puede usar, frase exacta obligatoria, errores que se ven como «sin resultados», filtros de pago y una ventana de 90 días que se recorta sin avisar.

Cómo lo hace Chatwoot y qué le falla: [docs/research/chatwoot-search.md](../../docs/research/chatwoot-search.md) y [chatwoot-issues.md §4](../../docs/research/chatwoot-issues.md#4-rendimiento-bandeja-consultas-colas-websockets-reportes). Diseño de partida: [02 §6](../../docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#6-otros-problemas-que-conviene-resolver-desde-el-diseño) («PostgreSQL full-text por tenant; motor externo solo si se mide la necesidad»).

Backlog: Cv20 (búsqueda global), C2 (búsqueda de contactos), journey A8. Spec 0031 del índice de [0000](../0000-mvp-scope/spec.md).

## 2. Objetivos / No objetivos

**Objetivos**
- **Una pantalla de búsqueda** con pestañas Todo, Conversaciones, Mensajes y Contactos (P1).
- **Ir directo por número**: `1532` o `#1532` abre la conversación si la persona puede verla.
- **Mensajes por texto**: palabras en cualquier orden, sin distinguir mayúsculas ni tildes, con la última palabra como prefijo («factu» encuentra «factura»), y frase exacta entre comillas (P2).
- **Contactos** por nombre, email, teléfono (con o sin `+`, espacios o guiones) e identificador del canal (usuario de Telegram, número de WhatsApp).
- **Conversaciones** por número y por los datos de su contacto.
- **Filtros para todos**: fechas, bandeja, remitente (cliente, agente, regla) y estado de la conversación (P3).
- **Permisos de la bandeja**: nadie encuentra lo que no puede abrir (P4).
- **Rápida con volumen**: cada tipo usa su índice, con un tiempo máximo por consulta y un error visible si se agota; nunca una lista vacía falsa (P5).
- **Resaltado** del término en los resultados, sin HTML del usuario.
- **Búsquedas recientes** en el navegador (P6).
- **Atajo `/`** y entrada en la paleta de comandos.

**No objetivos** (cada uno con su sitio)
- Buscar dentro de archivos adjuntos (PDF, imágenes): después, si se pide; el nombre del archivo sí entra (P7).
- Motor de búsqueda externo (Meilisearch, OpenSearch): solo si se mide la necesidad ([02 §6](../../docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#6-otros-problemas-que-conviene-resolver-desde-el-diseño)).
- Artículos del centro de ayuda: no existe todavía.
- Atributos personalizados y vistas guardadas: con «organizar conversaciones» (0024 del índice).
- Búsqueda semántica o por IA: fase 6.
- Búsqueda de correos por asunto: cuando exista el canal de correo (0022 del índice); el diseño la admite sin cambios de contrato.

## 3. Actores, tenant y permisos

- **Agente**: busca en las bandejas donde es miembro, las mismas que ve en la lista (`inboxes.VisibleIDs`). Ve notas internas en los resultados, como en la conversación.
- **Supervisor y administrador**: buscan en todas las bandejas de la empresa.
- **Contactos**: cualquiera con permiso de leer contactos los encuentra, como en la lista de contactos (spec 0007). Los contactos borrados no salen; los bloqueados sí, marcados. Los datos de un contacto anonimizado no se buscan (ya no existen).
- Todo es de una empresa (`tenant_id` de la sesión, RLS). Ninguna consulta de búsqueda devuelve datos de otra empresa (criterio de 0000 §70).
- Permiso nuevo: ninguno. Mensajes y conversaciones usan `conversations.read`; contactos, `contacts.read`.

## 4. Flujos

### Principal: buscar un texto

1. El agente pulsa `/` (o abre «Buscar» en el menú o en la paleta) y escribe «pedido 4412».
2. 300 ms después de la última tecla, la pantalla pide la pestaña activa. En «Todo» pide los tres tipos a la vez, 5 de cada uno.
3. El servidor arma una consulta por tipo, acotada a la empresa y a las bandejas visibles, con su índice y un tiempo máximo de 3 s.
4. Cada resultado muestra lo justo para reconocerlo:
   - **Conversación**: número, contacto, bandeja con su ícono de canal, estado, asignado y última actividad.
   - **Mensaje**: un fragmento con el término resaltado, quién lo escribió (cliente, agente, regla o nota interna), fecha, y conversación y contacto.
   - **Contacto**: nombre, email, teléfono, identificadores por canal y cantidad de conversaciones.
5. Abrir un mensaje lleva a su conversación con ese mensaje a la vista y marcado unos segundos.
6. «Ver más» trae la página siguiente (20 por página, cursor).

### Ir por número

- Si el texto es `#1532` o solo dígitos, la pestaña Conversaciones muestra primero la #1532 si existe y la persona puede verla. Si son solo dígitos, también busca teléfonos y mensajes con esos dígitos.

### Alternativos y de fallo

- **Menos de 2 caracteres** (y no solo dígitos): no busca; muestra las búsquedas recientes.
- **Tiempo agotado** en un tipo: esa sección muestra «La búsqueda tardó demasiado. Prueba con más palabras o un filtro de fechas.» con Reintentar; las otras secciones se muestran igual.
- **Sin resultados**: lo dice, y si hay filtros activos ofrece quitarlos.
- **Una conversación que la persona dejó de poder ver** (la sacaron de la bandeja) desaparece de los resultados en la búsqueda siguiente; abrirla desde un resultado viejo da el mismo 404 que hoy.
- **Sin conexión**: el mensaje habitual de la app; nada se guarda.

## 5. Reglas de negocio e invariantes

### 5.1 Texto de búsqueda

- Se recorta a 200 caracteres. Se quitan espacios de los extremos.
- **Mensajes**: se pasa a minúsculas y sin tildes (`unaccent`), se parte en palabras, y todas tienen que aparecer (Y), en cualquier orden; la última admite prefijo. Lo que va entre comillas tiene que aparecer seguido. Nunca se arma SQL con el texto: se construye el `tsquery` con funciones de PostgreSQL (`websearch_to_tsquery` y prefijo armado sobre lexemas ya normalizados), así una comilla o un signo no rompen la consulta.
- **Configuración del texto**: `simple` con `unaccent`, igual para todas las empresas: sirve para español, inglés y portugués sin reducir palabras a su raíz, y es la misma al indexar y al buscar (P2).
- **Contactos**: trigramas sobre nombre y email ya en minúsculas, y dígitos del teléfono; el identificador del canal por prefijo exacto.
- **Números**: `#?\d{1,12}` se prueba como número de conversación por igualdad, sin `LIKE`.

### 5.2 Qué se indexa

- Mensajes `message` y `note` con cuerpo. Los mensajes de sistema no.
- El nombre de los adjuntos se indexa junto al cuerpo del mensaje que los lleva (P7).
- Un mensaje se busca en cuanto se guarda (columna generada, sin trabajo en segundo plano).

### 5.3 Permisos

- Mensajes y conversaciones: `inbox_id = ANY(bandejas visibles)` en la misma consulta, no filtrando después (no se pierde una página por filtrar en Go).
- Contactos: sin filtro por bandeja, como la lista de contactos. La cantidad de conversaciones que se muestra cuenta solo las visibles.

### 5.4 Filtros

- Fechas (desde, hasta), sobre la fecha del mensaje o la última actividad de la conversación. Sin ventana fija: sin filtro se busca en todo, ordenado por lo más reciente (P3).
- Bandeja: una o varias, solo entre las visibles (una ajena se ignora como si no existiera).
- Remitente: cliente, agente (uno en particular o cualquiera), regla, nota interna.
- Estado de la conversación: abierta, pendiente, pospuesta, resuelta.
- Los filtros viven en la dirección de la página, así una búsqueda se puede compartir con un compañero (que verá solo lo que él puede ver).

### 5.5 Orden y páginas

- Mensajes: más recientes primero (`created_at DESC, id DESC`), cursor opaco. Sin ranking por relevancia en el MVP (P8).
- Conversaciones: número exacto primero, después última actividad.
- Contactos: coincidencia exacta de email o teléfono primero, después nombre.
- 20 por página, 5 en «Todo».

## 6. Concurrencia e idempotencia

- Solo lectura: no hay escrituras, ni trabajos, ni carreras de datos.
- La columna `tsvector` es generada (`GENERATED ALWAYS AS ... STORED`): no puede quedar desfasada del cuerpo del mensaje.
- Tiempo máximo con `SET LOCAL statement_timeout = '3s'` dentro de la transacción de lectura: una búsqueda pesada no puede ocupar una conexión más de 3 s ni frenar la ingesta.
- Rate limit por persona (30 búsquedas por minuto) con el limitador existente, para que el autocompletado no sature la BD.

## 7. Contratos

### API (OpenAPI, tag `search`)

| Método y ruta | Qué hace | Errores |
|---|---|---|
| `GET /api/v1/search?q=&types=&limit=` | Los tipos pedidos (por defecto los tres), `limit` por tipo (máx. 5). Cada sección trae sus resultados o su error (`timeout`) por separado. | 422 `query_too_short`, 429 |
| `GET /api/v1/search/messages?q=&cursor=&limit=&since=&until=&inbox_ids=&from=&agent_id=&status=` | Mensajes con fragmento y rangos a resaltar. | 422 `query_too_short`, `invalid_cursor`, `invalid_filter`; 429; 503 `search_timeout` |
| `GET /api/v1/search/conversations?q=&cursor=&limit=&...` | Conversaciones. | igual |
| `GET /api/v1/search/contacts?q=&cursor=&limit=` | Contactos. | igual |

- El fragmento llega como texto plano más una lista de rangos `[inicio, fin)` a resaltar, calculados en el servidor con la misma normalización que la búsqueda. El navegador nunca recibe HTML.
- `from`: `contact`, `agent`, `automation`, `note`.
- Para abrir un mensaje: el resultado trae `conversation_id` y `seq`; la conversación ya acepta cargar alrededor de un `seq` (si no, se añade `around_seq` a la lista de mensajes).

### Eventos

- Ninguno. La búsqueda no emite eventos ni realtime.

## 8. Datos

### Migración

- `CREATE EXTENSION IF NOT EXISTS unaccent;` y una función `omni_unaccent(text)` `IMMUTABLE` que la envuelve (la de PostgreSQL no lo es y no se puede usar en una columna generada).
- `messages.search_vector tsvector GENERATED ALWAYS AS (to_tsvector('simple', omni_unaccent(lower(body)))) STORED` e índice `GIN (tenant_id?, search_vector)` (con `btree_gin` si hace falta el tenant en el índice; se decide midiendo con `EXPLAIN`).
- Nombre de adjuntos: se suma a la columna generada si vive en la misma fila; si no, una columna `attachments.search_vector` con su propio índice y unión en la consulta.
- `contacts`: índices GIN de trigramas sobre `lower(name)` y `email`, e índice sobre los dígitos del teléfono. La consulta de la lista de contactos pasa a usar las mismas expresiones, así se acelera también.
- `contact_identities`: índice `(tenant_id, external_id text_pattern_ops)` para el prefijo.
- `pg_trgm` y `unaccent` en la migración (hoy `pg_trgm` solo está en el init de desarrollo). Ambas son extensiones de confianza: el dueño de la base las puede crear sin superusuario.
- Agregar una columna generada reescribe la tabla `messages`. Con los datos de hoy es instantáneo; la guía de actualización lo advierte para instalaciones grandes.

### Referencia Chatwoot y mejoras

| Concepto | Chatwoot @v4.20.3 | omni | Por qué cambia |
|---|---|---|---|
| Índice de mensajes | GIN de trigramas sobre `content` (`db/schema.rb:1537`), que `@@ to_tsquery` no usa | `tsvector` generado con configuración fija + GIN | La búsqueda usa el índice (#15828) |
| Consulta de mensajes | Frase exacta (`<->`) o `ILIKE '%q%'` | Palabras en cualquier orden, prefijo en la última, frase con comillas | Encuentra «la factura de marzo» con «factura marzo» |
| Conversaciones | `OR` entre columnas de `conversations` y `contacts` | Número por igualdad; contacto por su índice y después sus conversaciones visibles | Sin recorrer toda la cuenta (#16617) |
| Ventana | 90 días fijos, recorte silencioso | Sin ventana; filtro de fechas visible | El usuario sabe en qué busca |
| Filtros | De pago | Para todos | — |
| Errores | Lista vacía | Error visible por sección | #16617 |

## 9. UX

- **Entrada**: ícono de lupa arriba del menú lateral («Buscar», atajo `/`), y «Buscar…» en la paleta de comandos, que abre la pantalla con lo escrito.
- **Pantalla** `/search?q=…&tab=…`: caja de búsqueda grande con el foco al entrar, pestañas con contador («Mensajes 20+»), filtros en una fila de chips que abren menús (Fechas, Bandeja, Remitente, Estado), y la lista.
- **Recientes**: con la caja vacía y enfocada, las últimas 5 búsquedas de esa empresa en ese navegador, con un botón para borrarlas.
- **Teclado**: flechas para moverse entre resultados, Enter para abrir, `Escape` para salir de la caja, `Ctrl+Enter` para abrir en otra pestaña.
- **Estados**: cargando (esqueletos por sección), vacío, error por sección con Reintentar, sin conexión.
- **Móvil (375 px)**: la caja arriba, pestañas desplazables, filtros en una hoja inferior.
- Carga perezosa: toda la pantalla y su adaptador fuera del paquete inicial (hoy 244 KB de 250).

## 10. Observabilidad y auditoría

- Métricas: duración por tipo (histograma), tiempos agotados por tipo, resultados vacíos. Nunca el texto buscado.
- Logs: tipo, filtros usados (sí/no), duración, cantidad de resultados. Sin el texto ni los resultados.
- Sin auditoría: es lectura de lo que la persona ya puede ver.

## 11. Tests

- **Unitarios**: armado del texto (comillas, prefijo, signos, tildes, dígitos y `#`), cursor, rangos de resaltado.
- **Integración** (PostgreSQL real): cada tipo y filtro; palabras en cualquier orden; prefijo; tildes y mayúsculas; frase entre comillas; número exacto; teléfono con formatos distintos; notas visibles; un agente no encuentra mensajes de una bandeja donde no está; el tiempo agotado devuelve `search_timeout` y no una lista vacía.
- **Plan de consulta**: test que siembra 200k mensajes en dos empresas y comprueba con `EXPLAIN` que mensajes y contactos usan sus índices (sin `Seq Scan` sobre `messages`).
- **Aislamiento** (`tests/isolation`): las cuatro operaciones se declaran; la empresa B nunca ve datos de A aunque comparta palabras, números o teléfonos.
- **Web**: resaltado sin HTML, recientes, teclado, estados de error y vacío.
- **E2E**: un cliente escribe «pedido 4412», el agente lo encuentra desde `/`, abre el resultado y ve el mensaje marcado; `#número` abre la conversación.

## 12. Criterios de aceptación

- [ ] Dado un mensaje «Hola, mi pedido es el 4412», cuando busco «4412 pedido», entonces lo encuentro.
- [ ] Dado «Facturación de marzo», cuando busco «facturacion», «FACTU» o «factu», entonces lo encuentro.
- [ ] Dado `#1532` de una bandeja donde estoy, cuando lo busco, entonces es el primer resultado; si no estoy en esa bandeja, no aparece.
- [ ] Dado un contacto con teléfono +595 981 123456, cuando busco «0981123456» o «981 123 456», entonces lo encuentro.
- [ ] Dada una consulta que pasa de 3 s, entonces la sección dice que tardó demasiado y ofrece Reintentar; nunca muestra «sin resultados».
- [ ] Dada la empresa B con los mismos textos, entonces la búsqueda de A nunca devuelve nada de B.
- [ ] Con 200k mensajes sembrados, la búsqueda de mensajes usa el índice GIN y responde en menos de 300 ms en CI.
- [ ] El paquete inicial del panel sigue por debajo de 250 KB.

## 13. Rollout

- Migración que agrega la columna generada y los índices. Sin bandera: la pantalla aparece para todos al actualizar.
- La lista de contactos pasa a usar los índices nuevos; su contrato no cambia.

## 14. Clarificaciones

- 2026-12-19: Diego aprobó las 8 recomendaciones de §15 («Apruebo las 8»): pantalla propia `/search`, configuración `simple` con `unaccent` y prefijo, todo el historial, notas incluidas, 3 s configurables con `SEARCH_TIMEOUT`, 5 recientes por empresa en el navegador, nombre de adjuntos, más recientes primero.

## 15. Preguntas abiertas

Cada una con mi recomendación.

- **P1. Dónde vive la búsqueda.** ¿Pantalla propia con pestañas (como Chatwoot) o un buscador desplegable arriba con los primeros resultados? → **Recomiendo** pantalla propia `/search` con pestañas, más la entrada en la paleta y el atajo `/`. Un desplegable se queda corto con filtros y páginas.
- **P2. Cómo se compara el texto.** ¿Configuración `simple` (palabra por palabra, sin raíces) o `spanish` (encuentra «facturas» con «factura» pero falla con textos en inglés o portugués)? → **Recomiendo** `simple` con `unaccent` y prefijo en la última palabra: «factu» ya encuentra «factura» y «facturas», y sirve igual para cualquier idioma.
- **P3. Ventana de tiempo.** ¿Buscar en todo el historial o limitar como Chatwoot a 90 días? → **Recomiendo** todo el historial, ordenado por lo más reciente, con filtro de fechas visible y el tiempo máximo de 3 s como freno. Con el índice correcto no hace falta recortar.
- **P4. Notas internas en los resultados.** → **Recomiendo** incluirlas para agentes, supervisores y administradores, marcadas como «Nota interna», porque ya las ven en la conversación.
- **P5. Tiempo máximo.** ¿3 s por consulta? → **Recomiendo** 3 s, configurable con `SEARCH_TIMEOUT` para instalaciones grandes.
- **P6. Búsquedas recientes.** → **Recomiendo** las últimas 5 por empresa, guardadas solo en el navegador (no en el servidor), con botón para borrarlas.
- **P7. Adjuntos.** ¿Buscar por nombre de archivo ahora? → **Recomiendo** sí al nombre del archivo (barato y útil: «comprobante.pdf»), y dejar para después buscar dentro del contenido de PDF o imágenes.
- **P8. Orden de los mensajes.** ¿Más recientes primero o por relevancia? → **Recomiendo** más recientes primero: es lo que un agente busca casi siempre («lo que dijo ayer»), es predecible y pagina bien. La relevancia se puede sumar como opción después.

## 16. Notas de implementación

Diferencias con lo escrito arriba, y por qué:

- **Índice por expresión, no columna generada (§8).** Una columna `tsvector` generada en `messages` haría que cada lectura de mensajes (que usa `SELECT *`) arrastre el vector. En su lugar, la función `omni_search_vector(text)` define el texto buscable una sola vez y la usan el índice GIN y las consultas. La garantía es la misma: el índice no puede desfasarse del texto. El test `TestSearch_MessagesUseTheIndex` comprueba con `EXPLAIN` que la consulta usa `messages_search`.
- **Supervisores (§3).** Buscan en las mismas bandejas que ven en la lista y pueden abrir (las suyas), no en todas: así nadie encuentra lo que después no puede abrir. Los administradores, en todas.
- **Contactos por nombre (§5.5).** Primero los de email o teléfono exactos (en la primera página) y después por nombre sin tildes; los contactos sin nombre al final.
- **El nombre del contacto se compara sin tildes** (`omni_unaccent(lower(name))`, con su índice de trigramas). La lista de contactos de 0007 no cambia de comportamiento: aprovecha los índices de email y teléfono.
- **Prefijo siempre en la última palabra** (§5.1), salvo que tenga una sola letra.
- **El resaltado marca la palabra entera** que empieza con un término buscado, no solo la parte que coincide.
- **La paleta de comandos abre la búsqueda vacía**; no pasa lo escrito en la paleta.
- **Abrir un mensaje** marca el mensaje si está entre los cargados de la conversación (los últimos 50). Cargar alrededor de un mensaje más antiguo (`around_seq`) queda para después.
- **Filtros de bandeja y estado** en la pantalla son de una opción cada uno; la API ya acepta varios.
- **Pendiente (después):** ordenar por relevancia, buscar dentro de PDF e imágenes, asunto de correos (con el canal de correo).
