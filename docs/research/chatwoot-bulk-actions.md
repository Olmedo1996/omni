# Chatwoot: acciones masivas sobre conversaciones (comportamiento)

> Leído en Chatwoot v4.20.3 (solo comportamiento, nada de `enterprise/`, nada de código copiado). Fecha: 2026-12-15. Para la spec [0026](../../specs/0026-bulk-actions/spec.md).

## 1. Qué hace

**Selección (navegador)**
- En la lista de conversaciones aparece una casilla por fila y una casilla «seleccionar todo». «Seleccionar todo» marca solo las conversaciones cargadas en la lista y lo avisa con «Conversations visible on this page are only selected» (`app/javascript/dashboard/composables/chatlist/useBulkActions.js:44-55 @v4.20.3`, `app/javascript/dashboard/i18n/locale/en/bulkActions.json:17 @v4.20.3`, `app/javascript/dashboard/components/widgets/conversation/conversationBulkActions/Index.vue:162-165 @v4.20.3`).
- Con algo seleccionado, aparece sobre la lista una barra con el número de seleccionadas, limpiar, y los botones de las acciones (`conversationBulkActions/Index.vue @v4.20.3`).
- La paleta de comandos ofrece resolver, reabrir y posponer las seleccionadas en una sección «Bulk actions» (`app/javascript/dashboard/composables/commands/useBulkActionsHotKeys.js:59-80 @v4.20.3`).

**Acciones disponibles**
- Asignar agente o quitarlo; equipo o ninguno; añadir y quitar etiquetas; cambiar estado (abrir, resolver, posponer con fecha); ejecutar una macro (`useBulkActions.js:62-250 @v4.20.3`).
- Asignar agente y equipo, y ejecutar una macro, piden confirmación con el número: «Are you sure you want to assign {n} conversations to {agentName}?» (`bulkActions.json:6-7, 47 @v4.20.3`).
- La lista de agentes para asignar es la intersección de los miembros de todos los inboxes de la selección (`app/controllers/api/v1/accounts/assignable_agents_controller.rb:7-12 @v4.20.3`, `conversationBulkActions/BulkAgentActions.vue:43-44, 107-108 @v4.20.3`).
- Al resolver, el navegador deja fuera las conversaciones a las que les falta un atributo obligatorio y avisa «Some conversations … were skipped» (`useBulkActions.js:161-222 @v4.20.3`).

**Servidor**
- `POST /api/v1/accounts/:id/bulk_actions` con `type`, `ids`, `fields` (estado, asignado, equipo), `labels.add/remove` y `snoozed_until` (`config/routes.rb:76 @v4.20.3`, `app/controllers/api/v1/accounts/bulk_actions_controller.rb:61-82 @v4.20.3`).
- Solo valida que el agente y el equipo existan en la cuenta; luego encola un job y responde `200` vacío (`bulk_actions_controller.rb:4-8, 24-43 @v4.20.3`).
- El job filtra en silencio las conversaciones que la persona no puede ver y recorre el resto: quita etiquetas, añade etiquetas, pone la fecha de posponer y hace `update` de los campos, cada uno por separado y sin transacción común (`app/jobs/bulk_actions_job.rb:20-38, 61-67 @v4.20.3`). El resultado de `update` no se mira.
- Una macro sobre varias conversaciones usa el mismo patrón: `POST …/macros/:id/execute` con ids, `200` inmediato, y un job que salta en silencio las que no puede ver (`app/controllers/api/v1/accounts/macros_controller.rb:50-54 @v4.20.3`, `app/jobs/macros_execution_job.rb:4-26 @v4.20.3`).

## 2. Puntos débiles
- **Sin resultado por conversación**: el agente ve «Conversations assigned successfully» aunque el job no haya cambiado nada. Las que no podía ver, o las que fallaron al guardar, desaparecen sin aviso.
- **Sin límite de cantidad** en la petición: el tamaño solo lo limita la paginación de la lista.
- **Sin atomicidad por conversación**: etiquetas, estado y asignado se guardan en pasos separados; una conversación puede quedar a medias.
- **Sin idempotencia**: repetir la petición repite las acciones (y una macro con mensaje envía dos veces).
- **Reglas de asignación saltadas**: la validación solo mira que el agente exista en la cuenta; si no es miembro del inbox de esa conversación, el resultado depende de callbacks del modelo y no se informa.
- Issues reales:
  - #10731 asignar en lote no hacía nada porque la lista de inboxes seleccionados quedaba vacía: <https://github.com/chatwoot/chatwoot/issues/10731>
  - #6541 asignar en lote dejó de funcionar en una versión: <https://github.com/chatwoot/chatwoot/issues/6541>
  - #5911 quitar el equipo en lote creaba un mensaje de actividad inválido: <https://github.com/chatwoot/chatwoot/issues/5911>
  - #17044 posponer en lote mantiene la fecha anterior si no se mandan `fields`: <https://github.com/chatwoot/chatwoot/issues/17044>
  - #7572 pedía posponer en lote hasta una fecha concreta: <https://github.com/chatwoot/chatwoot/issues/7572>

## 3. «Siguiente conversación»
- Chatwoot no salta a la siguiente conversación al resolver. Lo más parecido es un enlace a la siguiente conversación **del mismo contacto** (`app/javascript/dashboard/components/widgets/conversation/ContactConversationLink.vue:43 @v4.20.3`).
- Nuestros principios de UX ya piden «siguiente conversación automática al resolver o posponer» (`docs/design/UX_PRINCIPLES.md` §1).

## 4. Qué tomamos y qué mejoramos en omni
| Chatwoot | omni |
|---|---|
| Casillas en la lista y barra de acciones al seleccionar | Igual, con teclado (`x` marca la fila, `Shift` + clic marca un rango) |
| «Seleccionar todo» marca lo cargado y lo avisa | Igual, con un máximo de 100 por operación |
| Job en segundo plano y `200` sin resultado | La petición hace el trabajo y responde con el resultado de cada conversación |
| Las que no puede ver desaparecen sin aviso | Cada una aparece con su motivo («no tienes acceso», «ya estaba resuelta», «Ana no es miembro de esa bandeja») |
| Pasos separados sin transacción | Cada conversación en su propia transacción: o se aplica todo lo pedido a esa conversación o nada |
| Repetir la petición repite las acciones | Clave de idempotencia por operación |
| Validación solo de existencia | Las mismas reglas que la acción sobre una sola conversación (0011, 0014, 0019, 0024) |
| Macro en lote asíncrona | Macro en lote con el mismo «todo o nada» por conversación de la 0024 |
| Sin siguiente conversación | Al resolver desde la conversación abierta se abre la siguiente de la lista |
