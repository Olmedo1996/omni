# 0037 · Unir contactos duplicados

**Estado:** Approved · **Módulo dueño:** `contacts` (mueve conversaciones por el paquete raíz de `conversations`) · **Fecha:** 2026-12-20

## 1. Problema

Una misma persona escribe por WhatsApp, por correo y desde el chat web, y omni crea un contacto por cada canal: uno con su teléfono, otro con su email y otro sin datos. El agente ve tres historiales sueltos, no sabe que es la misma persona y responde sin contexto. Hoy, si intenta poner en un contacto el email que ya tiene otro, recibe «Ya existe un contacto con este email» y no puede hacer nada más (spec 0007 §4, que dejó la fusión para esta spec).

El MVP lo promete (línea de backlog 0025 de la spec 0000) y la decisión D7 del plan lo acota: «nunca automática por nombre; sugerida por coincidencia de email o teléfono, confirmada por una persona, reversible y auditada» (`docs/plan/01_CONSOLIDACION_Y_PREGUNTAS.md:71`).

Chatwoot une contactos (`docs/research/chatwoot-contact-merge.md`), pero cualquier agente puede hacerlo, gana siempre el contacto principal sin mostrar qué se pierde, borra el duplicado sin registro ni vuelta atrás, y el widget une contactos solo con que un visitante escriba el email de otro.

## 2. Objetivos / No objetivos

**Objetivos**
- Unir **dos** contactos de la misma empresa en uno: el que queda se lleva las conversaciones, las identidades por canal, las notas y las sesiones del chat web del otro.
- Una **vista previa** con los dos valores de nombre, email y teléfono, donde se elige cuál queda en cada campo.
- Que el duplicado quede **marcado como unido**, con su historial, y que su enlace lleve al contacto que quedó.
- **Deshacer** la unión durante un tiempo (pregunta 4).
- **Sugerir** la unión cuando alguien intenta poner un email o teléfono que ya es de otro contacto.
- Registro en el historial de los dos contactos: quién unió, cuándo y qué campos cambiaron (sin valores).

**No objetivos** (ver §15)
- Uniones automáticas, por nombre o por cualquier otro dato. Nunca.
- Unir más de dos contactos de una vez, o desde la selección de la lista (más adelante si hace falta).
- Una lista de «posibles duplicados» calculada por omni (pregunta 7).
- Atributos personalizados y etiquetas de contacto: todavía no existen; cuando lleguen, esta unión los sumará.
- Iniciar una conversación desde el contacto o crear identidades a mano (otras partes de la línea 0025).

## 3. Actores, tenant y permisos

| Acción | admin | supervisor | agente |
|---|---|---|---|
| Ver la sugerencia de unir al chocar con un email o teléfono | sí | sí | ve el aviso, no el botón |
| Unir dos contactos | sí | sí | no |
| Deshacer una unión | sí | sí | no |

- Permiso nuevo `contacts.merge` para admin y supervisor (pregunta 1).
- Todo ocurre dentro de una empresa: los dos contactos y todo lo que se mueve llevan el mismo `tenant_id`, que sale de la sesión. La base de datos lo garantiza con las claves foráneas compuestas `(tenant_id, id)` que ya existen.
- Un contacto **borrado** o con **datos eliminados** no se puede unir: primero se restaura (spec 0007).

## 4. Flujos

### Principal: unir desde la ficha
1. En la ficha de un contacto, «Unir con otro contacto». Se busca el otro por nombre, email o teléfono (la búsqueda de la spec 0032).
2. Se elige cuál **queda** (por defecto, el que tiene más conversaciones; se puede cambiar con un botón «Intercambiar»).
3. La **vista previa** muestra, campo por campo, los dos valores y marca el que queda: el del contacto que queda, o el del otro si el suyo está vacío. Se puede elegir el otro valor en cada campo. Debajo, cuántas conversaciones, identidades (con su canal) y notas se mueven, y si alguno está bloqueado.
4. «Unir contactos». El contacto que queda muestra todo junto; el otro desaparece de la lista y su enlace lleva al que quedó con el aviso «Este contacto se unió con …».

### Principal: sugerencia al chocar
1. Al crear o editar un contacto, el email o teléfono ya es de otro: hoy responde `409 duplicate_contact` con su id.
2. Para quien puede unir, el aviso suma «Unir con ese contacto», que abre la vista previa con los dos (el contacto que se estaba editando queda; el valor nuevo que escribió se propone en ese campo).

### Principal: deshacer
1. Durante 7 días (pregunta 4), el historial del contacto que quedó muestra la unión con «Deshacer».
2. Deshacer devuelve al contacto unido sus datos, identidades, notas y sesiones del chat web, y las conversaciones que eran suyas. Las conversaciones que empezaron después por una identidad que vuelve, vuelven con ella.

### Alternativos y de fallo
- **Los dos tienen una conversación abierta en la misma bandeja** (solo puede haber una por contacto y bandeja): no se une; la vista previa lo dice y nombra la bandeja, para resolver o cerrar una antes (pregunta 5).
- **Uno está bloqueado**: el que queda queda bloqueado, con el motivo y el autor de ese bloqueo; la vista previa lo avisa (pregunta 6).
- **Alguien cambió uno de los dos mientras tanto**: `409 version_conflict`, la vista previa se recarga con los datos nuevos.
- **Unir un contacto consigo mismo** o con uno de otra empresa: `422` y `404`.
- **Repetir la misma unión** (doble clic, reintento): devuelve el mismo resultado sin hacer nada más.
- **Deshacer cuando el email o teléfono del unido ya lo tomó otro contacto**: ese campo vuelve vacío y el resultado lo dice.
- **Deshacer pasados los 7 días** o una unión ya deshecha: `409 merge_not_undoable`.
- **Llega un mensaje por una identidad mientras se une**: el mensaje termina en el contacto que queda (§6).

## 5. Reglas de negocio e invariantes

1. Una unión es siempre de dos contactos activos (no borrados) de la misma empresa, distintos.
2. Se mueven al que queda: `conversations.contact_id`, `contact_identities.contact_id`, `contact_notes.contact_id` y `widget_visitors.contact_id`. Los mensajes no guardan el contacto, así que no se tocan.
3. Los campos `name`, `email` y `phone` quedan con el valor elegido en la vista previa. El email y el teléfono que no quedan se descartan del contacto que queda, pero las identidades por canal de ese email o teléfono se mueven, así los mensajes que lleguen por ellos siguen yendo al mismo contacto.
4. El contacto unido queda con `merged_into_id`, `merged_at`, `deleted_at` y sin email ni teléfono (libera la unicidad). No aparece en listas ni búsquedas, «Restaurar» no lo trae de vuelta (solo «Deshacer») y su `GET` responde `200` con `merged_into_id` para que el panel redirija.
5. Bloqueo: si cualquiera estaba bloqueado, el que queda queda bloqueado (pregunta 6).
6. Respuestas: si el que queda tiene dos identidades en el mismo canal (por ejemplo dos números de WhatsApp en la misma bandeja), la respuesta va a la última por la que escribió el contacto, como ya hace omni (`ReplyIdentity`).
7. Una unión se puede deshacer una sola vez, dentro de los 7 días, y solo si el contacto que quedó no fue borrado ni anonimizado mientras tanto.
8. Eliminar los datos personales del contacto que quedó (spec 0007) borra también los datos guardados para deshacer sus uniones.

## 6. Concurrencia e idempotencia

- **Dos uniones a la vez sobre el mismo contacto:** la unión bloquea las dos filas con `SELECT … FOR UPDATE` en orden de id (sin interbloqueos) y comprueba la `version` de cada una que vino de la vista previa. La segunda espera, ve el cambio y responde `409 version_conflict`, o `409 contact_merged` si su contacto ya se unió a otro.
- **Mensaje entrante a la vez:** la ingesta lee la identidad y bloquea el contacto al que apunta. Si al bloquearlo lo encuentra unido, vuelve a leer la identidad (ya movida) y sigue con el que queda. Así un mensaje nunca termina en un contacto unido.
- **Conversación abierta en la misma bandeja:** se comprueba dentro de la transacción, con las dos filas bloqueadas; el índice único `conversations_one_active` es la última barrera.
- **Reintentos:** si el contacto unido ya apunta al que queda por una unión hecha por la misma persona, se devuelve esa unión sin repetirla.
- **Deshacer dos veces a la vez:** `UPDATE contact_merges SET undone_at = now() WHERE id = $1 AND undone_at IS NULL AND created_at > now() - interval '7 days' RETURNING …`; solo una lo logra.
- El evento en tiempo real `contact.merged` (o `contact.unmerged`) sale después del commit.

## 7. Contratos

- `GET /contacts/{id}/merge-preview?other={id}` (`contacts.merge`) → los dos contactos con su `version`, cuál se propone que quede, el valor propuesto por campo, cuántas conversaciones, identidades (por canal) y notas tiene cada uno, si alguno está bloqueado y las bandejas en conflicto (si las hay).
- `POST /contacts/{id}/merge` (`contacts.merge`) con `{other_id, kept_version, other_version, fields: {name: "kept"|"other", email: …, phone: …}}` → `200 Contact` (el que queda) + `ETag`. Errores: `404`, `409 version_conflict`, `409 contact_merged`, `409 merge_open_conversation` (con las bandejas), `409 contact_deleted`, `422 same_contact`.
- `POST /contacts/{id}/merges/{merge_id}/undo` (`contacts.merge`) → `200 {kept: Contact, restored: Contact, cleared_fields: [...]}`. Errores: `404`, `409 merge_not_undoable`.
- `GET /contacts/{id}` de un contacto unido → `200` con `merged_into_id` y `merged_at`.
- `409 duplicate_contact` de crear o editar (spec 0007) sigue igual; el panel ofrece la unión con el `existing_contact_id` que ya devuelve.
- Tiempo real (canal de la empresa): `contact.merged {kept_id, merged_id}` y `contact.unmerged {kept_id, restored_id}`; las pantallas abiertas del contacto unido saltan al que queda, y las de sus conversaciones actualizan el contacto.
- Límite: `contacts_merge_user`, 20 por minuto por persona.

## 8. Datos

- `contacts` suma `merged_into_id uuid NULL` (FK `(tenant_id, merged_into_id)` a `contacts`) y `merged_at timestamptz NULL`, con `CHECK` de que un unido está borrado y sin email ni teléfono.
- `contact_events.kind` suma `merged` (en los dos contactos, con los nombres de los campos que cambiaron) y `unmerged`.
- Tabla nueva `contact_merges` (con `tenant_id`, RLS forzada): `id`, `kept_id`, `merged_id`, `actor_user_id`, `created_at`, `undone_at`, `undone_by`, y lo necesario para deshacer: los valores originales de nombre, email, teléfono y bloqueo del unido y del que quedó, y los ids de lo que se movió (conversaciones, identidades, notas, sesiones del chat web).
- Retención: un job diario vacía los datos para deshacer de las uniones con más de 7 días (deja quién, cuándo y qué contactos). Eliminar los datos personales de un contacto los vacía en el acto.
- Ningún índice nuevo grande: las búsquedas son por `contact_id`, que ya está indexado en cada tabla.

### Referencia Chatwoot y mejoras

| Concepto | Chatwoot (@v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Quién une | cualquier agente (`contact_merges_controller.rb:5-28`) | admin y supervisor (`contacts.merge`) | Une historiales y descarta datos: es una decisión de quien gestiona |
| Datos en conflicto | gana el principal, sin vista previa (`contact_merge_action.rb:54-61`) | vista previa campo a campo, se elige cuál queda | El agente ve qué se pierde antes de confirmar |
| Duplicado | `destroy!` (`contact_merge_action.rb:63`) | marcado como unido, con historial y enlace al que quedó | Nada se pierde y los enlaces viejos siguen funcionando |
| Deshacer | no | 7 días | D7: reversible |
| Uniones automáticas | el widget une por email o teléfono (`contact_identify_action.rb:13-48`) | nunca; se sugiere al chocar con un email o teléfono | Nadie se pega al historial de otro escribiendo su email |
| Conversaciones abiertas | sin regla | no une si chocan en la misma bandeja | Una sola conversación abierta por contacto y bandeja (ADR-0029) |
| Registro | una línea de log | evento `merged` en los dos contactos y tabla `contact_merges` | Auditable |
| Simultaneidad | transacción sin bloqueo de filas | `FOR UPDATE` en orden, `version`, ingesta que sigue la unión | Ningún mensaje termina en un contacto unido |

## 9. UX

- **Ficha del contacto**: botón «Unir con otro contacto» (solo con `contacts.merge`) que abre un panel lateral: buscador, los dos contactos lado a lado con «Intercambiar», la tabla de campos con un selector por fila, el resumen («Se moverán 3 conversaciones, 2 identidades (WhatsApp, Correo) y 1 nota») y el botón «Unir contactos». Si hay conflicto de bandeja, el botón queda deshabilitado y el aviso nombra la bandeja con un enlace a esa conversación.
- **Aviso de duplicado** (crear o editar): suma «Unir con ese contacto» para quien puede.
- **Contacto unido**: su enlace redirige al que quedó con el aviso «Este contacto se unió con {nombre} el {fecha}».
- **Historial**: la entrada «Se unió con {nombre}» con «Deshacer» durante 7 días.
- Todo carga en diferido con la ficha del contacto: el primer bundle no crece.
- Textos en es (referencia) y en.

## 10. Observabilidad y auditoría

- Métricas: `omni.contacts.merged_total`, `omni.contacts.unmerged_total`, `omni.contacts.merge_conflicts_total{reason="open_conversation|version|merged"}`.
- Log de la unión con ids de empresa, contactos y persona; nunca nombre, email ni teléfono.
- Historial en los dos contactos (§8) y fila en `contact_merges`.

## 11. Tests

- **Integración:** unir mueve conversaciones, identidades, notas y sesiones del chat web; la elección de campos; el unido queda borrado, sin email ni teléfono, con `merged_into_id`; `GET` del unido; historial sin valores.
- Bandeja en conflicto → `409 merge_open_conversation` sin cambios; bloqueado → el que queda bloqueado; borrado → `409`; mismo contacto → `422`; contacto de otra empresa → `404`.
- Deshacer devuelve todo, incluidas las conversaciones nuevas por una identidad que vuelve; email ya tomado → campo vacío; pasados 7 días o dos veces → `409`.
- **Concurrencia:** dos uniones cruzadas (A en B y B en A) a la vez → una sola gana; un mensaje entrante por la identidad del unido mientras se une → termina en el que queda; dos deshacer a la vez → uno solo.
- **Aislamiento entre empresas:** la suite de la spec 0002 con los endpoints nuevos.
- **Web:** vista previa, intercambiar, elegir campos, conflicto de bandeja, aviso de duplicado con el botón, redirección del unido, deshacer.
- **E2E:** dos contactos de canales distintos se unen desde la ficha y el historial muestra la unión.

## 12. Criterios de aceptación

- [ ] Dados dos contactos con conversaciones en canales distintos, cuando un supervisor los une, entonces el que queda muestra todas las conversaciones y las identidades de los dos.
- [ ] Dado que se eligió el email del otro, cuando se une, entonces el que queda tiene ese email y el unido ninguno.
- [ ] Dado un agente, cuando intenta unir, entonces recibe `403`.
- [ ] Dada una conversación abierta de cada uno en la misma bandeja, cuando se intenta unir, entonces no cambia nada y se nombra la bandeja.
- [ ] Dado un mensaje que llega por la identidad del unido después de unir, entonces entra en el contacto que quedó.
- [ ] Dada una unión de hace menos de 7 días, cuando se deshace, entonces cada contacto vuelve a tener sus datos, identidades, notas y conversaciones.
- [ ] Dado el enlace de un contacto unido, cuando se abre, entonces lleva al contacto que quedó.

## 13. Rollout

- Sin flag: nada cambia hasta que alguien une dos contactos.
- Migración nueva; ninguna fusionada se edita.
- El permiso `contacts.merge` se suma a los roles admin y supervisor en el código de roles.

## 14. Clarificaciones

- P1–P8 (§15) → R: Diego aprobó las 8 recomendaciones tal como están (2026-12-20): unen admins y supervisores; vista previa campo a campo; el duplicado queda marcado como unido y su enlace lleva al que quedó; deshacer durante 7 días; no se une con una conversación abierta de cada uno en la misma bandeja; si uno está bloqueado, el que queda queda bloqueado; solo se sugiere al chocar con un email o teléfono; se une desde la ficha, de a dos.

## 15. Preguntas abiertas

1. **Quién puede unir.** ¿Admins y supervisores, no agentes? *Recomiendo que sí*: une historiales y descarta datos, como bloquear o borrar. En Chatwoot puede cualquier agente. Los agentes ven el aviso de duplicado y piden la unión a quien gestiona.
2. **Datos en conflicto.** ¿Vista previa campo a campo para elegir el nombre, el email y el teléfono que quedan, con la propuesta «el del que queda, o el del otro si está vacío»? *Recomiendo que sí*: Chatwoot decide solo y el agente no ve qué se pierde. Son solo tres campos, así que la tabla es corta.
3. **Qué pasa con el duplicado.** ¿Queda marcado como unido (borrado, sin email ni teléfono, con su historial) y su enlace lleva al contacto que quedó, en lugar de borrarlo del todo como Chatwoot? *Recomiendo que sí*: no se pierde el historial y los enlaces viejos en notas o correos siguen funcionando.
4. **Deshacer.** ¿Se puede deshacer durante 7 días, por quien puede unir, devolviendo datos, identidades, notas, sesiones del chat web y conversaciones (también las que empezaron después por una identidad que vuelve)? *Recomiendo que sí*, como pide D7. Pasados los 7 días se borran los datos guardados para deshacer, así no quedan copias de datos personales para siempre.
5. **Conversación abierta en la misma bandeja.** omni permite una sola conversación abierta por contacto y bandeja. Si los dos tienen una abierta en la misma, ¿no se une hasta que se resuelva una? *Recomiendo que sí*: es raro (suelen ser canales distintos) y resolver una sola por omni cambiaría el estado de una conversación sin que nadie lo decida. La vista previa nombra la bandeja y enlaza a la conversación.
6. **Contactos bloqueados.** Si uno de los dos está bloqueado, ¿el que queda queda bloqueado, con el motivo y el autor de ese bloqueo? *Recomiendo que sí*: si se bloqueó a alguien por abuso, unirlo no debe desbloquearlo por accidente. La vista previa lo avisa y se puede desbloquear después.
7. **Sugerencias.** ¿Solo se sugiere unir cuando alguien choca con un email o teléfono que ya es de otro contacto, sin una lista de «posibles duplicados» calculada por omni ni uniones automáticas? *Recomiendo que sí* por ahora: es lo que dice D7 (nunca por nombre, nunca solo) y el choque es la señal más segura. Una lista de posibles duplicados por nombre parecido se puede sumar después en su propia spec.
8. **Dónde se une.** ¿Desde la ficha del contacto (y desde el aviso de duplicado), de a dos? *Recomiendo que sí*: es donde Chatwoot lo pone y donde el agente ve los datos. Unir desde la selección de la lista o varios a la vez puede venir después si hace falta.

## 16. Notas de implementación

Decisiones tomadas al implementar, dentro de lo aprobado:

- **`picks` en lugar de `fields`.** El cuerpo de `POST /contacts/{id}/merge` lleva `picks: {name, email, phone}` con `kept` u `other`, el mismo objeto que devuelve la vista previa.
- **Lista de uniones.** Se suma `GET /contacts/{id}/merges` (`contacts.read`): las uniones que todavía se pueden deshacer, con quién la hizo y hasta cuándo. El historial la usa para mostrar «Deshacer»; deshacer sigue pidiendo `contacts.merge`.
- **Tiempo real.** No hay eventos `contact.merged` ni `contact.unmerged`: el contacto no tiene canal propio en tiempo real. Cada conversación que se mueve anuncia `conversation.updated`, así las bandejas abiertas muestran el contacto nuevo. Una ficha abierta del contacto unido salta al que quedó la próxima vez que se carga.
- **Conflicto de bandeja.** La vista previa nombra las bandejas en conflicto (`conflict_inboxes: [{id, name}]`) y el `409 merge_open_conversation` las trae en `meta.inbox_ids`. El aviso no enlaza a la conversación: la vista previa no sabe cuál de las dos conviene resolver.
- **Aviso de duplicado.** «Unir con ese contacto» aparece al editar un contacto en su ficha (el editado queda). Al crear uno nuevo sigue «Ver el contacto existente», porque todavía no hay contacto que unir. El valor que se había escrito no se propone en la tabla: la propuesta sale de los dos contactos guardados.
- **Sesiones del chat web.** Deshacer devuelve las sesiones que eran del contacto unido; las que empezaron después de la unión se quedan con el contacto que quedó.
- **Mensajes durante la unión.** Si la ingesta bloquea un contacto que resulta unido (o borrado para siempre), vuelve a leer la identidad y reintenta, así el mensaje termina en el contacto que quedó.
- **Repetir la misma unión.** Si el otro contacto ya está unido al que queda por la misma persona, responde `200` con el contacto que quedó y no hace nada más.
- **Limpieza.** El job diario `contacts.purge_merge_undo` vacía los datos para deshacer de las uniones de más de 7 días en todas las empresas; borrar para siempre los datos de un contacto los vacía en el momento.
