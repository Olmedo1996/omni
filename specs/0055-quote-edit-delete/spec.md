# 0055 · Citar, editar y borrar mensajes

**Estado:** Approved · **Módulo dueño:** conversations (canales en channels) · **Fecha:** 26 de diciembre de 2026

## 1. Problema
Hoy un agente no puede responder a un mensaje concreto: si el cliente manda tres preguntas, la respuesta no dice a cuál va. Tampoco puede corregir una errata ni retirar un mensaje mandado por error, aunque el canal lo permita. Y cuando el cliente cita, edita o retira un mensaje, omni no lo muestra.

Chatwoot cita en ambos sentidos, pero no deja editar, y su «borrar» solo cambia el texto en el panel: el cliente sigue viendo el mensaje. La edición entrante de Telegram pisa el texto sin dejar rastro. Ver `docs/research/chatwoot-quote-edit-delete.md`.

## 2. Objetivos / No objetivos
**Objetivos**
- Citar: el agente responde a un mensaje concreto; omni muestra las citas del cliente.
- Editar y borrar lo que la empresa mandó, solo donde el canal lo hace de verdad, y siempre en notas internas.
- Reflejar cuando el cliente edita o retira un mensaje, guardando lo que decía antes.

**No objetivos**
- Editar o borrar mensajes del cliente desde omni.
- Reenviar mensajes a otra conversación.
- Editar en WhatsApp, Messenger, Instagram o correo: sus API no lo permiten a la empresa.

## 3. Actores, tenant y permisos
- Citar: quien puede responder en la conversación.
- Editar o borrar un mensaje: solo su autor, y un administrador puede borrar cualquiera. Una nota: su autor la edita y la borra; un administrador también la borra.
- Todo con el tenant de la sesión; un mensaje de otra empresa responde 404.

## 4. Flujos
### Principal
1. Citar: en el menú de un mensaje, **Responder**. Sobre el editor aparece el citado, recortado, con una X para quitarlo. Al enviar, el mensaje guarda la cita y el canal la recibe donde la entiende.
2. Editar: **Editar** en el menú de un mensaje propio. El texto pasa al editor; **Guardar** cambia el mensaje en omni y en el canal. El mensaje muestra «editado»; al pasar el cursor se ve la hora.
3. Borrar: **Borrar** pide confirmar con el aviso de lo que pasa en el canal («El cliente también deja de verlo» o, donde el canal no borra, la opción no aparece). El mensaje queda como «Mensaje borrado por Ana» sin texto ni archivos.
4. Entrante: una cita del cliente se muestra igual que una de la empresa. Una edición deja el texto nuevo y «editado», con la versión anterior a un clic. Un mensaje retirado queda como «El cliente borró este mensaje»; quien tenga permiso de administrador puede ver lo que decía.

### Alternativos y de fallo
- El citado no está en la conversación (otro chat, o borrado de omni): la cita muestra «Mensaje no disponible».
- El canal rechaza la edición o el borrado (por ejemplo, pasó su plazo): omni no cambia nada y dice por qué.
- Editar o borrar mientras el mensaje todavía se envía: no se puede hasta que el canal lo acepte.

## 5. Reglas de negocio e invariantes
- Qué permite cada canal (capacidades, ADR-0007):

| Canal | Cita entrante | Cita saliente | Editar | Borrar | Edición o retiro entrante |
|---|---|---|---|---|---|
| Chat web | sí | sí | sí | sí | no |
| Telegram | sí | sí | sí, 48 h | sí, 48 h | edición |
| WhatsApp | sí | sí | no | no | no |
| Messenger | sí | solo en omni | no | no | no |
| Instagram | sí | solo en omni | no | no | retiro |
| Correo | no | sí (encabezados de respuesta) | no | no | no |
| Notas | sí | sí | sí, sin plazo | sí | — |

- «Solo en omni»: la cita se ve en el panel y el cliente recibe el texto sin ella.
- Plazo de editar y borrar: el que tenga el canal; Telegram 48 horas desde el envío.
- Una edición conserva cada versión anterior. Un borrado de la empresa quita el texto y los archivos del mensaje (se borran del almacenamiento como en la spec 0029) y deja quién y cuándo.
- Un retiro del cliente marca el mensaje y deja su texto solo para administradores, porque la empresa ya lo recibió; la retención general lo borra con la conversación.
- La búsqueda, el resumen y la IA usan solo el texto vigente: un mensaje borrado no aparece.
- Un mensaje con plantilla, reacción o encuesta no se edita.

## 6. Concurrencia e idempotencia
- Editar lleva la versión del mensaje; dos ediciones a la vez: la segunda responde 409.
- El envío al canal de una edición o un borrado es un trabajo (InsertTx en la misma transacción) idempotente por id de mensaje y versión; un reintento repite la misma llamada.
- Una edición entrante repetida (el proveedor reenvía el webhook) no agrega otra versión si el texto ya es ese.
- Borrar dos veces responde 204 la segunda.

## 7. Contratos
- `POST /conversations/{id}/messages` acepta `reply_to_message_id` (uuid). 422 `reply_to_not_found` si no es de esa conversación.
- `PATCH /messages/{id}` con `body` y `version`: 200 con el mensaje; 403 si no es el autor; 409 por versión; 422 `edit_unsupported` (canal o tipo de mensaje), `edit_expired`, `message_pending`.
- `DELETE /messages/{id}`: 204; 403; 422 `delete_unsupported`, `delete_expired`, `message_pending`.
- `GET /messages/{id}/versions`: versiones anteriores, para quien ve la conversación; el texto de un retiro del cliente solo para administradores.
- Mensaje en la API: `reply_to` (id, autor, extracto de 140 caracteres o `unavailable`), `edited_at`, `deleted_at`, `deleted_by`.
- Capacidades del canal en `ProviderCapabilities`: `quote`, `edit`, `delete`, `edit_window_seconds`.
- Realtime: `message.updated` ya existe y se usa para edición y borrado.
- Webhooks salientes (spec 0043): `message.updated` y `message.deleted` nuevos.

## 8. Datos
- `messages`: `reply_to_message_id uuid NULL` (FK compuesta con tenant, ON DELETE SET NULL), `reply_to_provider_id text NULL` (cita entrante a algo que omni no tiene), `edited_at`, `deleted_at`, `deleted_by uuid NULL`, `deleted_by_contact boolean`.
- `message_versions`: tenant_id, message_id, body, created_at, RLS; borra en cascada con el mensaje.
- Índice parcial para la cita por id del proveedor dentro de la conexión.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (v4.21.0) | omni | Por qué cambia |
|---|---|---|---|
| Cita | `content_attributes.in_reply_to` y `in_reply_to_external_id` | columnas con FK | integridad y búsqueda del citado |
| Editar saliente | no existe | Telegram, chat web, notas | corregir erratas donde el canal lo permite |
| Edición entrante | pisa el texto | guarda versiones | saber qué decía antes |
| Borrar | solo en el panel | solo donde el canal borra, con aviso | no dar una falsa idea al agente |
| Retiro del cliente | marca borrado | marca y guarda para administradores | la empresa ya lo recibió; sirve ante disputas |

## 9. UX
- Menú del mensaje (el de reacciones de la spec 0045): Responder, Editar, Borrar, según el canal y el autor.
- Cita sobre el mensaje: barra de color con el autor y el extracto; tocarla lleva al original y lo resalta un momento.
- Atajos: con el foco en un mensaje, R responde y E edita el último mensaje propio; Escape cancela.
- «editado» y «Mensaje borrado» en texto pequeño, con la hora al pasar el cursor.
- El widget del chat web muestra citas, ediciones y borrados al visitante; el visitante puede citar.

## 10. Observabilidad y auditoría
- Métrica `omni_message_changes_total{action,channel,result}`.
- El registro de auditoría (spec 0050) guarda las ediciones y los borrados de la empresa, sin el texto.

## 11. Tests
- Integración: cita entrante y saliente en WhatsApp, Telegram, Instagram, chat web y correo con los simuladores; edición y borrado en Telegram (incluido el plazo vencido) y chat web; edición entrante de Telegram y retiro de Instagram; versiones.
- Aislamiento: cada endpoint nuevo y el trabajo de envío.
- Concurrencia: dos ediciones a la vez.
- Web: menú según capacidades, cita en el editor, edición en línea, borrado con aviso, versiones.
- E2E en el chat web: cita, edita y borra; el visitante lo ve.

## 12. Criterios de aceptación
- Un agente responde a un mensaje concreto y en WhatsApp y Telegram el cliente lo ve como respuesta a ese mensaje.
- En Telegram y en el chat web un agente corrige y retira su mensaje, y el cliente ve el cambio.
- Donde el canal no edita ni borra, las opciones no aparecen.
- Una edición del cliente en Telegram deja el texto nuevo y el anterior a la vista.

## 13. Rollout
- PR1: citar (datos, API, canales, panel y widget).
- PR2: editar y borrar (salientes y entrantes, versiones, auditoría, webhooks).

## 14. Clarificaciones
Recomendaciones revisadas y aprobadas según la regla de trabajo de Diego («Continúa automáticamente», 24 de diciembre de 2026):
1. Borrar solo donde el canal borra de verdad; en el resto la opción no aparece. Evita la falsa idea de Chatwoot.
2. Guardar las versiones anteriores de una edición, de la empresa y del cliente.
3. Un retiro del cliente se marca y su texto queda solo para administradores.
4. Solo el autor edita; el autor o un administrador borra.
5. Plazo de Telegram 48 horas, controlado antes de llamar al canal.
6. Cita saliente en Messenger e Instagram solo en omni hasta confirmar su API.
7. Un mensaje borrado sale de la búsqueda, del resumen y del contexto de la IA.
8. Dos PR: primero citar, después editar y borrar.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación (PR1)
- Una cita entrante guarda el id del mensaje citado y también el id del proveedor: si el citado se borra, la cita sigue diciendo que era una respuesta («Mensaje no disponible»).
- Telegram cita con `reply_parameters` y `allow_sending_without_reply`: si Telegram ya no tiene el citado, el texto sale igual.
- En el correo, citar un correo pone su Message-ID en In-Reply-To; el asunto sigue siendo el de la conversación.
- Un mensaje al cliente que cita una nota responde 422 `reply_to_not_found`; el editor no la manda si la persona cambió de nota a mensaje.
- El widget muestra las citas del equipo; que el visitante cite desde el widget queda para la segunda parte (la API pública ya acepta `reply_to_message_id`).


## 17. Notas de implementación (PR2)
- Editar y borrar llaman al canal en el momento, no con un trabajo en cola: primero una transacción valida, después la llamada al canal sin transacción abierta, y al final otra transacción bloquea el mensaje, revisa `edit_version` y guarda. Si el canal se niega, omni no cambia nada y responde 422 `change_rejected` (con el código del canal en `meta.code`).
- Las rutas son `PATCH` y `DELETE /conversations/{id}/messages/{message_id}` y `GET .../versions`, dentro de la conversación, en lugar de `/messages/{id}`: así la visibilidad se revisa igual que para leer el hilo.
- La edición es en el mismo globo (texto, Guardar, Cancelar, Escape) y no en el editor de abajo, para no pisar un borrador a medias.
- Telegram recibe ediciones del cliente solo si el webhook pide `edited_message`. La revisión de conexión registra de nuevo los webhooks que no lo piden.
- Un mensaje borrado vacía su texto y su lugar y elimina sus archivos (y lo que la IA leyó de ellos): ni la búsqueda, ni el resumen, ni la IA lo vuelven a ver. Lo que el contacto borró queda como versión «retirada», visible solo para administradores.
- El visitante del chat web cita desde el widget con **Responder** debajo de cada mensaje.
