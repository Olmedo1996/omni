# Búsqueda en Chatwoot

> Fecha: 2026-12-19 · Versión de referencia: Chatwoot `v4.20.3` (copia local de solo lectura; no se ha leído `enterprise/`). Solo comportamiento: no se copia código. Cada hecho lleva `ruta:línea @v4.20.3`.

## 1. Qué hace

- **Una pantalla de búsqueda** con pestañas Todo, Contactos, Conversaciones, Mensajes y Artículos (`app/javascript/dashboard/modules/search/search.routes.js:11-24`, `config/routes.rb:247-254`). La API tiene un endpoint por tipo y uno que devuelve los cuatro a la vez (`app/controllers/api/v1/accounts/search_controller.rb:2-20`).
- **Atajo**: la tecla `/` enfoca la caja de búsqueda si no se está escribiendo en otro campo; `Escape` la desenfoca (`app/javascript/dashboard/modules/search/components/SearchInput.vue:18-24`).
- **Espera 500 ms** tras la última tecla y no busca con menos de 2 caracteres, salvo que sean solo dígitos (para el número de conversación) (`SearchInput.vue:28-31`).
- **Búsquedas recientes**: guarda las 3 últimas en el navegador, solo si tienen al menos 2 caracteres (`RecentSearches.vue:11,24`).
- **Páginas de 15** resultados por tipo, con «ver más» (`app/services/search_service.rb:45-47,91-92,105-106`).
- **Resalta el término** en el texto del mensaje (`MessageContent.vue`).

### Qué busca en cada tipo

| Tipo | Campos | Cómo | Fuente |
|---|---|---|---|
| Contactos | nombre, email, teléfono, identificador | `ILIKE '%q%'` sobre cada columna, unidos con `OR` | `search_service.rb:187-198` |
| Conversaciones | número visible, y nombre, email, teléfono e identificador del contacto, asunto del correo | `JOIN contacts` y `ILIKE '%q%'` con `OR` entre columnas de dos tablas | `search_service.rb:33-48` |
| Mensajes | contenido | Tres caminos según banderas: `ILIKE '%q%'`; `content @@ to_tsquery(...)` con las palabras unidas por «seguida de» (frase exacta); o un motor externo de pago con caída a SQL | `search_service.rb:50-107` |

- Los mensajes incluyen las **notas privadas**: la consulta parte de todos los mensajes de la cuenta (`search_service.rb:110`).
- **Ventana de 90 días** para mensajes, configurable con `SEARCH_TIME_RANGE_LIMIT_DAYS` (`lib/limits.rb:17-18`, `search_service.rb:110,215-217`). Un «desde» anterior se recorta en silencio (`search_service.rb:219-224`).
- **Permisos**: un agente solo ve mensajes y conversaciones de sus bandejas; el administrador, o quien está en todas las bandejas, ve todo (`search_service.rb:25-27,111,116-130,175-181`). Los contactos no se filtran por bandeja (`search_service.rb:187-198`).
- **Filtros** (fecha, remitente contacto o agente, bandeja) solo con la función de pago «advanced_search» (`search_service.rb:136-142,207-213`; `SearchView.vue:258-270`).

### Índices

- El único índice sobre `messages.content` es GIN de **trigramas** (`db/schema.rb:1537`). La ruta `@@ to_tsquery` no lo puede usar y además no fija la configuración del texto (`search_service.rb:86-89`).

## 2. Qué le falla

- **Lenta con volumen**: la búsqueda de conversaciones recorre todas las de la cuenta por el `OR` entre tablas; 2,5 s de mediana con 387k conversaciones y errores 500 que la pantalla muestra como «sin resultados» ([#16617](https://github.com/chatwoot/chatwoot/issues/16617)).
- **Mensajes sin índice útil**: 8,7 s por búsqueda con 5,4M de mensajes, el 71 % del tiempo de la BD ([#15828](https://github.com/chatwoot/chatwoot/issues/15828)).
- **`LOWER()` anula el índice de trigramas** en el filtro de contactos ([#14549](https://github.com/chatwoot/chatwoot/issues/14549)).
- **Frase exacta obligatoria** en la ruta GIN: «factura marzo» no encuentra «la factura de marzo» (`search_service.rb:86`).
- **Errores tragados**: un tiempo agotado se ve como lista vacía (#16617).
- **Filtros de pago** y ventana fija de 90 días que se recorta sin avisar.

Las issues completas están en [chatwoot-issues.md §4](chatwoot-issues.md).

## 3. Qué toma omni y qué cambia

- Toma: pantalla con pestañas por tipo, `/` para enfocar, espera tras teclear y mínimo de caracteres, número de conversación exacto, búsquedas recientes, resaltado, permisos por bandeja, notas incluidas para quien las puede ver.
- Cambia: una consulta por tipo con su propio índice (`tsvector` generado con configuración fija + GIN para mensajes, trigramas para contactos), palabras en cualquier orden con prefijo en la última, tiempo máximo por consulta con error visible, filtros incluidos para todos, sin ventana fija oculta. Detalle en la spec 0032.
