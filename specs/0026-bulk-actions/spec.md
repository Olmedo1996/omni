# 0026 · Acciones masivas y siguiente conversación

**Estado:** Implemented (2026-12-15; aprobada por Diego el 2026-12-15) · **Módulo dueño:** conversations (las macros llegan por un puerto que bootstrap conecta con replies) · **Depende de:** 0011, 0014, 0015, 0018, 0019, 0024 · **Fecha:** 2026-12-15

> Backlog: parte de la línea 0027 `macros-and-canned` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs) que la [0024](../0024-canned-responses-and-macros/spec.md) dejó para una spec propia (Cv16 y «siguiente conversación automática»).
> Referencias: [chatwoot-bulk-actions](../../docs/research/chatwoot-bulk-actions.md) (análisis de comportamiento de Chatwoot v4.20.3), [chatwoot-features](../../docs/research/chatwoot-features.md) Cv16, [UX_PRINCIPLES](../../docs/design/UX_PRINCIPLES.md) §1. Solo comportamiento; no se copia código.

## 1. Problema
Hoy en omni cada cambio se hace conversación por conversación. Después de una campaña, de una caída o de un fin de semana, un supervisor tiene decenas de conversaciones iguales que resolver, etiquetar o repartir, y lo hace abriendo una por una.

Chatwoot tiene acciones masivas, pero responde «hecho» antes de hacer nada, salta en silencio lo que no puede tocar, guarda cada cambio por separado y repite todo si se repite la petición ([análisis](../../docs/research/chatwoot-bulk-actions.md) §2). El supervisor no sabe qué quedó hecho.

Además, al resolver una conversación el agente vuelve a la lista y elige la siguiente a mano, aunque nuestros principios de UX piden saltar a la siguiente sola.

## 2. Objetivos / No objetivos
**Objetivos**
- **Seleccionar varias conversaciones** en la lista: casilla por fila, `x` sobre la fila enfocada, `Shift` + clic para un rango y «seleccionar las cargadas».
- **Barra de acciones** con lo seleccionado: resolver, reabrir, asignar (a mí, a una persona o a nadie), derivar a un equipo o a ninguno, añadir y quitar etiquetas, cambiar la prioridad y aplicar una macro.
- Las mismas acciones en la paleta de comandos (`Ctrl/Cmd+K`) cuando hay selección.
- **Resultado por conversación**: cuántas se cambiaron, cuántas ya estaban así y cuáles no se pudieron, con el motivo. Las que fallaron quedan seleccionadas para reintentar o corregir.
- **Cada conversación en su propia transacción**, con las mismas reglas que la acción individual. Una conversación que falla no frena a las demás.
- **Idempotencia**: repetir la petición (doble clic, red que se corta) no repite nada.
- **Siguiente conversación**: al resolver desde la conversación abierta, se abre la siguiente de la lista.

**No objetivos**
- Seleccionar «todas las que cumplen el filtro» aunque no estén cargadas (ver §15, pregunta 2).
- Posponer en lote: todavía no hay operación de posponer en la API (igual que en la 0024).
- Borrar conversaciones, cambiar de bandeja, fusionar o exportar en lote.
- Acciones masivas sobre contactos.
- Enviar un mensaje escrito en el momento a varias conversaciones: eso es una campaña (Fase 5). Solo se envía a través de una macro (ver §15, pregunta 4).
- Deshacer una operación masiva.

## 3. Actores, tenant y permisos
- No hay permiso nuevo. Cada acción exige, **sobre cada conversación**, lo mismo que la acción individual:
  - Resolver y reabrir: `conversations.write` y ver la bandeja (0011).
  - Asignar: la regla de la 0014 (un agente toma una sin dueño o entrega la suya; supervisión y administración reasignan siempre). La persona elegida tiene que ser miembro de la bandeja de esa conversación.
  - Equipo: la regla de la 0019.
  - Etiquetas y prioridad: `conversations.write` (0018).
  - Macro: la regla de la 0024 (poder hacer cada una de sus acciones).
- Una conversación que la persona no puede ver cuenta como **no encontrada** en el resultado, sin decir de qué bandeja es: no se filtra información de otras bandejas.
- El tenant sale de la sesión; los ids de otra empresa son «no encontrada» como cualquier id inexistente.

## 4. Flujos
### Principal: resolver 20 conversaciones
1. En la lista, el supervisor marca 20 conversaciones (casillas, `x` o `Shift` + clic). Aparece la barra: «20 seleccionadas · Resolver · Asignar · Equipo · Etiquetas · Prioridad · Macro · Quitar selección».
2. Pulsa **Resolver**. Con más de 1 conversación se pide confirmación: «¿Resolver 20 conversaciones?».
3. El navegador manda `POST /api/v1/conversations/bulk` con `{idempotency_key, conversation_ids, action: {type: "resolve"}}`.
4. El servidor procesa las conversaciones una a una, cada una en su transacción, y responde `200` con el resultado de cada una.
5. La barra muestra «18 resueltas · 1 ya estaba resuelta · 1 no se pudo». Un enlace «Ver cuáles» despliega la que falló con su motivo («Ana la tiene asignada y no eres supervisor»). Las 18 se quitan de la selección; la que falló queda marcada.

### Asignar a una persona
- El selector muestra las personas que son miembro de **todas** las bandejas de la selección, como Chatwoot. Si la selección mezcla bandejas y nadie es miembro de todas, el selector lo dice y ofrece «a mí» y «a nadie».
- Aun así el servidor comprueba cada conversación: si la persona dejó la bandeja entre medias, esa conversación sale con `not_inbox_member`.

### Etiquetas
- «Añadir etiquetas» y «Quitar etiquetas» con el mismo editor de la 0018. Añadir respeta el máximo de 10 por conversación: si una pasaría de 10, esa conversación falla con `tags_limit` y las demás siguen.

### Aplicar una macro
1. Elige la macro. Se muestra la lista de acciones con nombres reales pero **sin variables resueltas** (cada conversación tiene las suyas), y el número: «Aplicar "Cerrar envío" a 12 conversaciones».
2. Si la macro envía un mensaje al cliente, la confirmación lo dice aparte: «Enviará un mensaje a 12 clientes» (ver §15, pregunta 4).
3. Cada conversación se aplica con el «todo o nada» de la 0024. El resultado de cada conversación es `applied`, `unchanged` o el primer motivo que impidió aplicarla (`variable_missing`, `not_inbox_member`, `conversation_resolved`, `window_closed`…).

### Siguiente conversación
1. El agente resuelve la conversación abierta (botón, paleta o macro que resuelve).
2. Si la resolvió con éxito y la lista tiene otra conversación después de esa, se abre esa. Si era la última, se abre la anterior; si la lista queda vacía, se muestra el estado vacío.
3. Se puede desactivar en el menú de la cuenta («Abrir la siguiente al resolver»). La preferencia se guarda en el navegador (ver §15, pregunta 5).
4. Las acciones masivas no mueven la conversación abierta, salvo que la abierta deje de estar en la lista por el filtro; entonces se aplica la misma regla.

### Fallos
- Más de 100 conversaciones: `422 too_many_conversations`. La barra no deja pasar de 100 y lo explica.
- Lista vacía, ids repetidos o una acción mal formada: `422 validation_failed`.
- Misma clave con otro cuerpo: `409 idempotency_key_reused`.
- Macro que cambió desde que se mostró: `409 macro_changed`; la barra vuelve a cargarla.
- Fallo de una conversación: va en el resultado, no corta las demás. Los motivos posibles están en §7.
- Error inesperado del servidor a mitad: las conversaciones ya procesadas quedan hechas (cada una tenía su transacción) y quedan anotadas con la clave. Al reintentar con la misma clave, el servidor devuelve lo ya hecho y procesa solo las que faltaban.

## 5. Reglas de negocio e invariantes
- **1 a 100 conversaciones** por operación, sin repetir. 100 es el máximo de una página de la lista.
- **Una acción por operación.** Para varias cosas a la vez está la macro.
- **Cada conversación se procesa en su transacción**, con la conversación bloqueada `FOR UPDATE`, usando las mismas operaciones de dominio que la acción individual. No hay un camino aparte con menos reglas.
- **No se comprueba la versión que vio el navegador** (no hay `If-Match` por conversación): la persona actúa sobre el estado actual, como lo haría una regla. Las reglas que dependen del estado (dueño, transición válida) se comprueban dentro de la transacción.
- **Resultado por conversación**, siempre uno de:
  - `changed`: la acción cambió algo.
  - `unchanged`: ya estaba así (resolver una resuelta, añadir una etiqueta que ya tenía, poner la prioridad que ya tenía).
  - `failed` con un motivo de §7.
- **Orden**: las conversaciones se procesan en el orden recibido (el de la lista). Así, si dos se reabren y chocan con la regla de una conversación activa por contacto (0011), gana la primera y la otra sale con `active_conversation_exists`.
- Un mensaje enviado por una macro en lote es un mensaje normal con `origin: macro`, como en la 0024. Cada uno respeta la ventana de respuesta de su canal.

## 6. Concurrencia e idempotencia
- **Doble clic o reintento**: `UNIQUE (tenant_id, idempotency_key)` en `bulk_operations`. La fila se crea antes de procesar (`ON CONFLICT DO NOTHING`); si ya existía con el mismo cuerpo, se devuelve el resultado guardado y se procesan solo las conversaciones que aún no tienen resultado.
- **Resultado por conversación** en `bulk_operation_items` con `PRIMARY KEY (tenant_id, operation_id, conversation_id)`. Cada fila se inserta **en la misma transacción** que el cambio de esa conversación. Si la transacción falla, no queda ni el cambio ni la fila; si se confirma, quedan los dos. Un reintento nunca aplica dos veces.
- **Macros**: la clave de cada conversación se deriva de la operación (`bulk-<operation_id>-<conversation_id>`) y pasa a la aplicación de la 0024, así que también es idempotente por sí sola.
- **Dos supervisores actúan a la vez** sobre conversaciones que se cruzan: cada conversación se bloquea `FOR UPDATE` en su transacción y la segunda operación ve el estado que dejó la primera (por ejemplo `unchanged` o `not_owner`). Sin mutex de Go ni Redis.
- **Un agente cambia una conversación mientras el lote la procesa**: el bloqueo serializa; el que llega después se encuentra la versión nueva (el individual recibe su `409 version_conflict` de siempre).
- **Sin llamadas de red dentro de las transacciones**: los envíos se encolan con River `InsertTx` en la transacción de cada conversación, como cualquier mensaje.
- **Duración**: 100 conversaciones con transacciones cortas caben en una petición. Para no bloquear la conexión indefinidamente hay un plazo total (15 s); las que no se llegan a procesar salen con `not_processed` y se pueden reintentar con la misma clave (ver §15, pregunta 1).

## 7. Contratos
**API (OpenAPI)**
- `POST /api/v1/conversations/bulk`, con `X-CSRF-Token`. Permiso `conversations.write`.
  - Cuerpo: `{idempotency_key, conversation_ids[1..100], action}`.
  - `action` es uno de:
    - `{type: "resolve"}`
    - `{type: "reopen"}`
    - `{type: "assign", user_id | null}` (`user_id` puede ser la propia persona)
    - `{type: "set_team", team_id | null}`
    - `{type: "add_tags", tags[1..10]}` y `{type: "remove_tags", tags[1..10]}`
    - `{type: "set_priority", priority}`
    - `{type: "apply_macro", macro_id, macro_version}`
  - `200`: `{operation_id, duplicate, summary: {changed, unchanged, failed, not_processed}, items: [{conversation_id, outcome, reason?}]}`.
  - Errores: `409 idempotency_key_reused`, `409 macro_changed`, `422 too_many_conversations`, `422 validation_failed`, `404` si la macro o la persona o el equipo no existen.
- Motivos de `failed`: `not_found`, `forbidden`, `not_owner`, `invalid_transition`, `active_conversation_exists`, `not_inbox_member`, `team_not_found`, `tags_limit`, `macro_not_applicable` (con el primer motivo de la 0024 en `detail`), `conversation_changed` (otro cambio a la vez agotó el reintento).

**Línea de tiempo**
- Cada conversación deja el mismo rastro que la acción individual: `resolved`, `reopened`, `assigned`, `transferred`, `unassigned`, `team_changed` y `macro_applied`, con la persona que hizo el lote como actor. Etiquetas y prioridad no dejan evento, igual que hoy.
- Qué conversaciones tocó cada lote queda en `bulk_operation_items` (§8).

**Tiempo real**
- Cada conversación cambiada publica su `conversation.updated` (y `message.created` si una macro envía), en su transacción, como hoy. Las listas de todos se actualizan solas. No hay aviso propio del lote.

## 8. Datos
- `bulk_operations(tenant_id, id, idempotency_key, actor_user_id, action jsonb, request_hash, total, created_at)`. `UNIQUE (tenant_id, idempotency_key)`. RLS.
- `bulk_operation_items(tenant_id, operation_id, conversation_id, outcome, reason, created_at)`. `PRIMARY KEY (tenant_id, operation_id, conversation_id)`, FK a `bulk_operations` `ON DELETE CASCADE`. RLS.
- Las dos se borran a los 30 días con el trabajo diario de limpieza que ya borra `macro_applications` (0024).
- `conversation_events` no cambia: cada conversación ya registra su resolución, asignación, etc.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Petición | `POST bulk_actions`, job y `200` vacío (`bulk_actions_controller.rb:4-8`) | `POST conversations/bulk`, trabajo en la petición y resultado por conversación | El supervisor sabe qué se hizo |
| Conversaciones sin acceso | Filtradas en silencio (`bulk_actions_job.rb:61-67`) | `failed: not_found` | Nada desaparece sin aviso |
| Cambios de una conversación | Pasos separados sin transacción (`bulk_actions_job.rb:20-38`) | Una transacción por conversación con las operaciones de dominio | Ninguna queda a medias ni salta reglas |
| Repetición | Repite todo | `bulk_operations` + `bulk_operation_items` con clave | Doble clic sin efectos |
| Cantidad | Sin límite | 1–100 | Peticiones acotadas |
| Macro en lote | Job, sin resultado (`macros_execution_job.rb:4-26`) | «Todo o nada» de 0024 por conversación, con motivo | Mismo contrato que la macro individual |

## 9. UX
- **Lista**: casilla a la izquierda de cada fila, visible al pasar el ratón, con foco de teclado y siempre visible cuando ya hay algo seleccionado. `x` marca la fila enfocada; `Shift` + clic marca el rango; `Esc` quita la selección.
- **Barra de acciones** encima de la lista mientras hay selección, con el número y los botones; en pantallas estrechas los botones pasan a un menú «Acciones».
- **«Seleccionar las cargadas»** en la barra: marca lo cargado hasta 100 y lo dice («Se seleccionaron las 30 cargadas»).
- **Confirmación** con el número en todas las acciones con más de una conversación, y aparte cuando una macro envía mensajes a clientes.
- **Mientras se procesa**: la barra muestra «Aplicando…» y bloquea otra acción; las filas no desaparecen hasta tener el resultado.
- **Resultado** en la barra, con «Ver cuáles» para las fallidas (número, contacto y motivo en lenguaje claro). Las fallidas quedan seleccionadas.
- **Paleta**: con selección, la sección «Seleccionadas (N)» ofrece las mismas acciones.
- **Ayuda de atajos** (`?`): añade `x` y `Esc`.
- **Siguiente conversación**: opción en el menú de la cuenta, activada por defecto.
- Todo el texto en i18n (es y en). Diseño con los componentes de `@omni/ui` y la misma densidad de la lista (estilo libredesk).

## 10. Observabilidad y auditoría
- Métrica `omni_bulk_operations_total{action, result}` y histograma de duración y tamaño.
- Log por operación: tenant, actor, acción, total y contadores. Sin ids de contacto ni texto de mensajes.
- Span por operación con un hijo por conversación.
- Cada cambio queda en la línea de tiempo de su conversación como hoy, y `bulk_operation_items` guarda qué lote lo hizo durante 30 días.

## 11. Tests
- **Unitarios**: validación de la petición, cálculo del resumen, motivos, selección y rango en el navegador, regla de siguiente conversación.
- **Integración**:
  - Resolver un lote mezclado (abiertas, ya resueltas, de otra bandeja, de otro dueño) y comprobar cada resultado.
  - Asignar a alguien que no es miembro de una de las bandejas.
  - Añadir etiquetas hasta pasar el máximo en una sola.
  - Reabrir dos conversaciones del mismo contacto y bandeja: gana la primera.
  - Macro en lote con una variable que falta en una conversación: esa falla y las demás se aplican.
- **Concurrencia**:
  - La misma petición dos veces a la vez: un solo cambio por conversación y la misma respuesta.
  - Dos lotes que se cruzan sobre las mismas conversaciones.
  - Reintento tras cortar la petición a mitad (las ya hechas no se repiten).
- **Aislamiento de tenant**: ids de otra empresa salen `not_found`; `bulk_operations` y `bulk_operation_items` en la suite de aislamiento (0005), con sus casos de `docs/MULTITENANCY_SECURITY.md` §9.
- **Web**: barra, confirmación, resultado parcial, paleta y atajos, con MSW.
- **E2E**: seleccionar tres conversaciones, resolverlas, ver el resumen; abrir una, resolverla y comprobar que se abre la siguiente.

## 12. Criterios de aceptación
- [ ] Dado un supervisor con 20 conversaciones marcadas, cuando las resuelve, entonces ve cuántas se resolvieron, cuántas ya lo estaban y cuáles no se pudieron, con el motivo.
- [ ] Dado un agente sin acceso a una bandeja, cuando manda ids de esa bandeja, entonces salen como «no encontrada» y las demás se procesan.
- [ ] Dado un doble clic en «Resolver», cuando llegan dos peticiones con la misma clave, entonces cada conversación se resuelve una sola vez y las dos respuestas coinciden.
- [ ] Dada una macro que envía un mensaje, cuando se aplica a 12 conversaciones y en una falta el email del contacto, entonces se envían 11 mensajes y la otra queda sin cambios con el motivo.
- [ ] Dada una conversación abierta en pantalla, cuando el agente la resuelve, entonces se abre la siguiente de la lista; con la opción desactivada, se queda en la resuelta.
- [ ] Dadas 101 conversaciones, cuando se intenta una acción, entonces la barra no lo permite y la API responde `422 too_many_conversations`.

## 13. Rollout
- Migración nueva con las dos tablas; sin cambios en las existentes.
- Sin feature flag: no hay usuarios reales todavía.
- La siguiente conversación queda activada para todos al publicarse; cada uno la puede apagar.

## 14. Clarificaciones
- P: ¿Spec propia o dentro de la 0024? → R: Propia, justo después (Diego, 2026-12-15, pregunta 6 de la 0024).
- P: ¿Se mezcla con posponer? → R: No; posponer no tiene API todavía.
- **2026-12-15 (Diego):** aprobó las 6 recomendaciones de §15 («Aprobar las 6»): en la petición con un máximo de 100; solo lo cargado en la lista; resolver, reabrir, asignar, equipo, etiquetas, prioridad y macro; macros que envían, con confirmación aparte; siguiente conversación activada por defecto y guardada en el navegador; quedan seleccionadas las que fallaron.

## 15. Preguntas abiertas (decididas el 2026-12-15, ver §14)
1. **¿En la petición o en segundo plano?** Opciones: (a) el servidor procesa el lote en la petición, hasta 100 y con un plazo de 15 s, y responde con el resultado; (b) lo encola y el navegador consulta el progreso. **Recomiendo (a)**: con 100 como máximo y transacciones cortas cabe de sobra, el resultado llega al instante y no hace falta pantalla de progreso. Si el plazo no alcanza, lo que falte sale como «sin procesar» y se reintenta con la misma clave.
2. **¿Qué se puede seleccionar?** Opciones: (a) solo lo cargado en la lista, hasta 100, como Chatwoot; (b) además «todas las que cumplen el filtro», aunque sean miles. **Recomiendo (a)**: (b) necesita el modo en segundo plano, un límite mucho más alto y una confirmación más fuerte, y hoy no hay volumen que lo pida. Queda anotado para cuando haya usuarios reales.
3. **¿Qué acciones entran?** Propuesta: resolver, reabrir, asignar (a mí, a una persona, a nadie), equipo, añadir y quitar etiquetas, prioridad y macro. **Recomiendo todas**: reutilizan operaciones que ya existen y cubren lo que hace Chatwoot salvo posponer.
4. **¿Macros que envían mensajes, en lote?** Opciones: (a) permitirlas, con una confirmación aparte que dice a cuántos clientes se escribe; (b) no permitir en lote macros que envían o anotan. **Recomiendo (a)**: es el caso más útil («responder y cerrar» tras una incidencia), cada mensaje va a su propia conversación con su ventana de canal, y el máximo de 100 evita que sea una campaña.
5. **Siguiente conversación al resolver.** Opciones: (a) activada por defecto, con opción para apagarla guardada en el navegador; (b) desactivada por defecto; (c) guardada en el servidor por persona. **Recomiendo (a)**: es lo que piden nuestros principios de UX y guardarla en el navegador no necesita tabla ni API. Si más adelante hay preferencias de persona en el servidor (notificaciones, spec 0030), se mueve allí.
6. **¿Qué pasa con la selección tras el resultado?** Opciones: (a) se quitan las que salieron bien y quedan marcadas las que fallaron; (b) se limpia toda. **Recomiendo (a)**: deja listo el reintento o la corrección sin volver a buscarlas.

## 16. Notas de implementación (2026-12-15)
- **Operación guardada.** `bulk_operations` guarda la acción como texto (no `jsonb`) y la fila se crea solo cuando la primera conversación cambia o ya estaba así; una petición que no toca nada no deja rastro. Los ítems guardan solo `changed` y `unchanged`, sin motivo: las que fallaron se vuelven a intentar si se repite la petición con la misma clave, que es lo que pide «reintentar». La limpieza borra las operaciones de más de 30 días.
- **Respuesta.** Los `items` no llevan `conversation_id`: van en el mismo orden que `conversation_ids` de la petición. Así una respuesta no confirma que existe una conversación de otra empresa (suite de aislamiento).
- **Motivos.** Asignar a alguien que no existe sale como `not_inbox_member` en ese ítem. Un equipo que no existe en la empresa responde `422 unknown_team` para toda la petición, porque es un error del pedido y no de una conversación. Si la macro cambia de versión a mitad de la operación, las que faltan salen `macro_not_applicable` con detalle `macro_changed`; si ya había cambiado antes de empezar, `409 macro_changed`. Sin permiso sobre la conversación sale `not_owner` (asignada a otra persona) o `forbidden` (no la puede tocar).
- **Barra.** La columna de la lista es estrecha en cualquier pantalla, así que la barra siempre muestra un botón principal (**Resolver**, o **Reabrir** en el filtro Resueltas) y el menú **Acciones** con el resto. Asignar, Equipo, Prioridad y Macro muestran su lista dentro del mismo menú, con **Volver**, en lugar de submenús: así la primera carga no trae los submenús de Radix (queda en 249.1 KB gzip, límite 250 KB de la ADR-0023).
- **Asignar.** La lista de personas es la intersección de los miembros de las bandejas de lo seleccionado; mientras carga, lo dice.
- **Confirmaciones.** Con más de una conversación siempre se confirma; con una sola, solo si es una macro que envía mensajes. Una macro que envía pide su propia confirmación con el número de clientes, aunque sea una.
- **Seleccionar las cargadas** aparece en la barra, así que se ve cuando ya hay al menos una seleccionada (o con `x`).
- **Paleta.** `CommandPalette` no tiene secciones; las acciones de la selección van primero con el prefijo «Seleccionadas (N): …».
- **Siguiente conversación.** La opción está en el menú de la cuenta como «Al resolver: abrir la siguiente / quedarme en la conversación», guardada en el navegador (`omni.nextOnResolve`). Se abre la siguiente que sigue en la lista; si no hay, la anterior; si no queda ninguna, la bandeja. Funciona al resolver desde la cabecera, la paleta, el panel de macros y en lote cuando la abierta sale de la lista.
- **E2E.** El recorrido está en `e2e/whatsapp.spec.ts`, después del de macros, porque necesita conversaciones y el Meta falso tiene un solo número.
- **Guía de prueba local:** [docs/guides/bulk/README.md](../../docs/guides/bulk/README.md).

