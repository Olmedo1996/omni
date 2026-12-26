# 0053 · Campos obligatorios para resolver

**Estado:** Approved · **Módulo dueño:** attributes (la marca); conversations (la regla al resolver) · **Depende de:** 0026, 0031, 0038 · **Fecha:** 2026-12-26

> Referencias: [chatwoot-required-to-resolve](../../docs/research/chatwoot-required-to-resolve.md), [ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md) (punto 2 del orden), [0038 atributos y vistas](../0038-custom-attributes-and-views/spec.md). Solo comportamiento; no se copia código de Chatwoot.

## 1. Problema
Una empresa necesita que cada conversación cerrada tenga el motivo de la baja, el número de pedido o el resultado de la venta, para sus reportes y su CRM. Hoy un agente resuelve sin completar nada y el dato se pierde.

## 2. Objetivos / No objetivos
**Objetivos**
1. El administrador marca un atributo de conversación como **obligatorio para resolver**, en todas las bandejas o en algunas.
2. Resolver una conversación con un obligatorio vacío no se puede: el servidor responde `422 required_attributes_missing` con las claves que faltan.
3. Al pulsar Resolver con vacíos, la pantalla pide esos campos en un diálogo y los guarda y resuelve en una sola llamada.
4. Acciones masivas, macros y reglas no resuelven las conversaciones con vacíos; hacen el resto y dicen cuántas quedaron sin resolver y por qué.

**No objetivos**
- Obligatorios al crear o al asignar.
- Atributos de contacto obligatorios.
- Valores condicionales («si el motivo es Otro, pide el detalle»).

## 3. Actores, tenant y permisos
- **Administrador** (`attributes.manage`): marca y desmarca, y elige bandejas.
- **Miembro del inbox** (`conversations.write`): al resolver completa los que faltan; necesita poder editar atributos de conversación, que ya tiene.
- **El cliente** (widget, correo «cerrar»): puede terminar su conversación sin completar nada: los atributos son internos.
- El tenant sale de la sesión o de los metadatos del job.

## 4. Flujos
1. Ajustes → Atributos → editar «Motivo de baja» → casilla **Obligatorio para resolver** y, opcional, las bandejas donde aplica.
2. Ana pulsa **Resolver** en una conversación de esas bandejas con el motivo vacío: se abre «Completa para resolver» con ese campo; al guardar se resuelve.
3. Si otra persona lo completó mientras tanto, el servidor no pide nada.
4. En la selección masiva de 10, 3 sin motivo: se resuelven 7 y el resultado dice «3 sin resolver: falta completar campos obligatorios».
5. Una macro «Cerrar venta» (etiqueta + resolver) en una conversación sin el campo: pide los campos primero; si la persona cancela, no corre la macro.
6. Una regla con «Resolver»: el resto de acciones se aplica; resolver queda como omitido con el motivo en el historial de la regla.

## 5. Reglas de negocio e invariantes
1. Vacío es: ausente, nulo o texto con solo espacios. En una casilla, `false` cuenta como respondido. `0` es un número.
2. Un atributo solo de contacto no puede ser obligatorio para resolver (`422`).
3. Bandejas vacías = todas. Una bandeja borrada se ignora.
4. Un atributo borrado deja de pedirse.
5. Los valores enviados con resolver se validan como cualquier valor de la 0038 (tipo, lista, largo) y se guardan antes de comprobar los obligatorios, en la misma transacción.
6. Resolver una conversación ya resuelta sigue siendo `409` como hoy; la comprobación va después de ver que se puede resolver.
7. Lo comprueba el servidor siempre: personas, API pública, masivo, macros y reglas. No lo comprueba el cierre por el cliente.

## 6. Concurrencia e idempotencia
- Resolver toma el lock de la fila de la conversación (como hoy); los valores y la comprobación se leen bajo ese lock, así que otra pestaña que borra el valor a la vez queda antes o después, nunca a medias.
- Reintentar un resolver con los mismos valores da el mismo resultado.

## 7. Contratos
### API
- `AttributeDefinition` y su creación/edición suman `required_to_resolve: boolean` y `resolve_inbox_ids: uuid[]` (solo con `model=conversation`).
- `POST /conversations/{id}/resolve` acepta un cuerpo opcional `{ "attributes": { clave: valor } }`.
- Error nuevo `422 required_attributes_missing` con `missing: [{key, name}]`.
- Masivo: el resultado por conversación suma el motivo `required_attributes_missing`.
- Reglas: la acción `resolve` puede quedar `skipped` con `required_attributes_missing`.

### Realtime
- Sin eventos nuevos: el cambio de atributos y el de estado ya se publican.

## 8. Datos
- `attribute_definitions.required_to_resolve boolean NOT NULL DEFAULT false`, CHECK solo con `model = 'conversation'`.
- `attribute_definitions.resolve_inbox_ids uuid[] NOT NULL DEFAULT '{}'`.

### Referencia Chatwoot y mejoras
| Tema | Chatwoot v4.21 | omni | Por qué |
|---|---|---|---|
| Dónde se marca | Lista en ajustes de la cuenta | En el atributo, con bandejas | Se ve junto al campo y se acota por bandeja |
| Quién lo hace cumplir | El panel; el servidor en la edición de pago | El servidor, siempre | La API y las reglas también lo respetan |
| Valores al resolver | Dos llamadas | Una sola | Sin estado a medias |
| Macro cancelada | Corre igual | No corre | Lo que ve la persona es lo que pasa |

## 9. UX
- Ajustes → Atributos: casilla «Obligatorio para resolver» y selector de bandejas («Todas» por defecto). En la lista, una marca «Obligatorio».
- Diálogo «Completa para resolver»: los campos que faltan, con su tipo, y los botones Resolver y Cancelar.
- Masivo y macros: el aviso dice cuántas quedaron sin resolver.

## 10. Observabilidad y auditoría
- Contador `omni_resolve_blocked_total{source}` (person, bulk, macro, rule, api).
- Auditoría (0050): marcar o desmarcar un atributo ya se registra como cambio del atributo.

## 11. Tests
- Unitarios: qué es vacío por tipo, alcance por bandeja.
- Integración: resolver bloqueado y luego con valores; masivo con mezcla; macro; regla; atributo borrado; bandeja fuera del alcance; el cliente cierra.
- Aislamiento: los campos nuevos no exponen datos de otra empresa (los endpoints ya están declarados).
- Web: el diálogo, el aviso masivo, la casilla en ajustes. E2E del flujo 2.

## 12. Criterios de aceptación
- Una conversación con un obligatorio vacío no se puede resolver por ninguna vía de la empresa.
- Completar en el diálogo resuelve en un paso.
- Masivo, macros y reglas siguen con lo demás y dicen qué no resolvieron.

## 13. Rollout
Sin marca: ningún atributo nace obligatorio.

## 14. Clarificaciones
- P1: ¿Alcance por bandeja o de toda la empresa? → R: por bandeja, vacío = todas (2026-12-26).
- P2: ¿Las reglas también? → R: sí; omiten resolver con el motivo y hacen el resto (2026-12-26).
- P3: ¿Una macro con el diálogo cancelado? → R: no corre (2026-12-26).
- P4: ¿El cliente que cierra desde el widget? → R: puede, los atributos son internos (2026-12-26).

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- El chequeo vive en `transition()` de conversations, con la fila bloqueada: el mismo camino sirve a la persona, al lote, a las macros y a las reglas. Los valores que trae «Resolver» se guardan antes del chequeo y en la misma transacción.
- Macro con «Resolver» y un atributo vacío: no se aplica nada (la macro corre en una transacción) y el paso dice `required_attributes_missing`. El panel no abre el aviso: la persona completa el campo y aplica la macro otra vez.
- El proceso worker también conecta los atributos con conversations, porque las reglas corren ahí; sin eso una regla resolvía igual.
- Un atributo borrado deja de exigirse en el acto: la lista de tipos ya no lo trae, aunque sus valores sigan purgándose.
