# Base de conocimiento y copiloto: cómo lo resuelve Chatwoot

> Investigación para la spec 0041. Solo comportamiento y textos visibles: no se copia código.
> Chatwoot v4.21.0 sin `enterprise/` (la lógica de Captain vive ahí y no se lee); se usan las pantallas,
> los textos de la interfaz y los controladores públicos. Citas: `ruta @v4.21.0`.

## 1. Dos bases de conocimiento separadas

Chatwoot tiene dos cosas que se parecen y no se hablan entre sí:

| | Centro de ayuda (Help Center) | Documentos y FAQ de Captain |
|---|---|---|
| Para quién | El cliente: portales públicos con categorías y artículos (`routes/dashboard/helpcenter/helpcenter.routes.js @v4.21.0`) | La IA: lo que lee el asistente (`routes/dashboard/captain/documents`, `.../responses @v4.21.0`) |
| Qué se carga | Artículos escritos a mano, por portal y categoría, con idiomas | Documentos por URL o PDF (hasta 10 MB) y FAQ pregunta/respuesta (`i18n/locale/en/integrations.json` `CAPTAIN.DOCUMENTS.FORM`, `CAPTAIN.RESPONSES.FORM @v4.21.0`) |
| De dónde salen las FAQ | — | Se generan de cada documento y de conversaciones resueltas, y quedan para aprobar («Captain grouped recurring customer questions into FAQ suggestions», `CAPTAIN.RESPONSES.SUGGESTIONS_BANNER`) |
| Estado | Borrador / publicado | Documento: actualizado, necesita actualizar, actualizando, falló (con motivo: página no encontrada, acceso denegado, tiempo agotado, contenido vacío) (`CAPTAIN.DOCUMENTS.FILTERS.STATUS`, `SYNC_ERRORS`) |
| Uso | El cliente busca | «Usado en N conversaciones» por documento y por FAQ |

Problema que se ve: quien escribe un buen artículo del centro de ayuda tiene que cargarlo otra vez como documento para que la IA lo use, o apuntar Captain a la URL pública del portal y esperar que lo rastree.

## 2. Copiloto

- Panel lateral en la conversación («Ask Copilot», `CAPTAIN.COPILOT @v4.21.0`), con aviso «Copilot can make mistakes. Check important info.».
- Propuestas de arranque en píldoras: resumir, sugerir respuesta, qué conversaciones esperan mi respuesta, historial del cliente, cuáles se pueden cerrar, comparar meses (`CAPTAIN.COPILOT.PROMPTS`).
- Historial de chats pasados, «New chat», expandir/achicar, «Use this» para llevar el texto al cuadro de respuesta.
- En v4.21 el copiloto también **propone acciones** (etiquetar, asignar, resolver, enviar respuesta a varias conversaciones) y pide aprobación con un aviso de lo que no se puede deshacer («The customer gets this reply, and it can't be unsent», `CAPTAIN.COPILOT.APPROVAL.WARNINGS`); las aprobaciones vencen.
- Muestra los pasos que dio («Show steps») y una barra de progreso al revisar muchas conversaciones.

## 3. Sugerencias en la conversación

- Sugerir respuesta corre en un job y llega por websocket (`app/jobs/captain/reply_suggestion_job.rb @v4.21.0`); vuelve a comprobar el permiso de la persona sobre la conversación antes y después de generar el borrador.
- Etiquetas y prioridad sugeridas (`app/controllers/api/v1/accounts/conversations/suggestions_controller.rb @v4.21.0`), detrás de una bandera de función.

## 4. Fallos frecuentes que se reportan (issues públicos y foros)

- Documentos que quedan «updating» para siempre o fallan sin decir por qué en versiones anteriores (de ahí los estados y motivos nuevos).
- El rastreo de una URL trae menús, pies y cookies como contenido.
- Sin forma de saber qué fuente usó la IA para una respuesta, más allá del contador por documento.
- Todo depende de una clave de OpenAI de la instalación; no hay proveedor por empresa ni costo visible.

## 5. Qué toma omni y qué mejora

1. **Una sola base**: artículos escritos en omni, FAQ y páginas web en un mismo lugar; lo que se escribe para clientes sirve para la IA sin cargarlo dos veces. El centro de ayuda público queda para otra spec, sobre los mismos artículos.
2. **Fuentes citadas**: cada respuesta del copiloto y cada sugerencia lista los artículos o FAQ que usó, con enlace.
3. **Estados con motivo** para cada página web, como Chatwoot v4.21, y sin quedar colgada: un job con tiempo máximo y reintento manual.
4. **Solo el contenido**: de una página se extrae el texto principal (sin menú, pie ni scripts).
5. **Proveedor y costo por empresa** (spec 0040): los embeddings y el copiloto cuentan en el presupuesto.
6. **Sin acciones del copiloto en esta spec**: proponer y aplicar cambios con aprobación queda para después, cuando el copiloto ya sea confiable leyendo.
7. **Búsqueda que funciona sin embeddings**: si la empresa no eligió modelo de embeddings, la búsqueda usa el texto completo de la spec 0032; con modelo, combina las dos.
