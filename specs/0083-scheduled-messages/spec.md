# 0083 · Mensajes programados

**Estado:** Approved · **Módulo dueño:** conversations · **Depende de:** 0012, 0052, 0056 · **Fecha:** 2027-01-02

## 1. Problema
Un agente que quiere escribirle al cliente mañana temprano («¿Pudiste ver el presupuesto?») tiene que acordarse y
volver. Los recordatorios (0052) avisan al agente, pero no escriben por él. Chatwoot v4.21.0 no programa mensajes
dentro de una conversación: solo campañas con `scheduled_at`
([investigación](../../docs/research/chatwoot-scheduled-messages.md)). Diego eligió esta mejora segunda de las cuatro
previas al rediseño (2027-01-02).

## 2. Objetivos / No objetivos
**Objetivos**
1. Programar una respuesta de texto desde el editor: rápido (en 1 hora, en 3 horas, mañana a las 9, el lunes a las 9)
   o fecha y hora, de 1 minuto a 180 días.
2. Sale a nombre de quien la programó, con los permisos que tenga en ese momento.
3. Por defecto no sale si el contacto escribió después de programarla: un seguimiento que ya no hace falta.
4. Lista sobre el editor con lo que espera (editar, cancelar) y lo que no salió, con el motivo, hasta quitarlo.
5. No sale a una conversación resuelta.

**No objetivos**
- Archivos, opciones, citas, correo (asunto y copias) y plantillas programadas.
- Una marca «programado» en el mensaje enviado.
- Avisar por la campana cuando uno no sale: queda en la lista de la conversación.

## 3. Actores, tenant y permisos
- Programar: `conversations.write` y ver la conversación. Una regla o el asistente no programan.
- Editar o cancelar uno que espera: su autor, un supervisor o un administrador (`conversations.reassign`).
- Quitar uno que no salió: cualquiera que escriba en la conversación.
- El envío corre en un trabajo global que, por empresa, actúa como el autor (`tenancy.ActAs`): membresía y rol
  leídos al momento de enviar.

## 4. Flujos
1. El agente escribe, toca **Programar envío**, elige «Mañana a las 9:00» y **Programar**. El editor queda vacío y
   la lista muestra «Se envía el … · lo programó tú».
2. Cada 30 segundos el trabajo `conversations.send_scheduled` toma los vencidos (`FOR UPDATE SKIP LOCKED`, 100 por
   empresa), los bloquea, vuelve a comprobar y envía con el caso de uso normal de enviar.
3. Si el contacto escribió, la conversación se resolvió o el canal no acepta, queda «No se envió: …».

## 5. Reglas
1. Texto de 1 a 20 000 caracteres, formato texto o markdown; `send_at` de 1 minuto a 180 días.
2. Hasta 10 esperando por conversación (409 `too_many_scheduled`).
3. Idempotente por `client_id`: un reintento devuelve el primero (200).
4. Editar solo mientras espera (409 `schedule_done`) y con la versión leída (409 `version_conflict`).
5. `cancel_on_reply` (por defecto sí): se salta si hay un mensaje entrante posterior a su última edición
   (`skipped`, `contact_replied`).
6. Conversación resuelta al vencer: `skipped`, `conversation_resolved`. Programar en una resuelta: 409.
7. El envío fallido por motivos que una persona puede resolver queda `failed` con su motivo
   (`reply_window_closed`, `contact_not_writable`, `not_assignee`, `not_connected`, `credentials_invalid`,
   `capability_unsupported`, `author_no_access`, `author_gone`). Otro error deja el mensaje esperando y se reintenta
   en la siguiente corrida.
8. Quien deja la empresa pierde lo que programó (borrado en cascada de la membresía): nadie envía a su nombre.
9. La lista muestra los que esperan y los que no salieron en los últimos 7 días.

## 6. Concurrencia e idempotencia
- El mensaje sale con `client_message_id` `scheduled:<id>`: si el trabajo se corta después de enviar, el reintento
  encuentra el mensaje y no duplica.
- Bloqueo del mensaje programado y de la conversación en la misma transacción que el envío y el cambio de estado.
- Editar o cancelar durante el envío espera el bloqueo; después ve el estado final.

## 7. Contratos
`GET/POST /api/v1/conversations/{id}/scheduled-messages`,
`PATCH/DELETE /api/v1/conversations/{id}/scheduled-messages/{scheduled_id}`; esquemas `ScheduledMessage`,
`ScheduledMessageList`, `ScheduleMessageRequest`, `UpdateScheduledMessageRequest`. Errores nuevos
`invalid_schedule` (422), `too_many_scheduled` y `schedule_done` (409).

## 8. Datos
Migración `20270223100000_scheduled_messages.sql`: tabla `scheduled_messages` con RLS, índice parcial de pendientes
por hora y claves foráneas a la conversación y a la membresía del autor (ambas en cascada).

## 9. UX
- Botón de reloj con calendario **Programar envío** junto a **Enviar**, solo para un mensaje de texto sin archivos,
  opciones, cita ni campos de correo, y con la ventana abierta.
- Diálogo: atajos, fecha y hora (hora del navegador), casilla **No enviarlo si el contacto escribe antes**.
- Lista sobre el editor: reloj para los que esperan (**Editar**, **Cancelar envío**), aviso para los que no salieron
  (**Quitar**).

## 10. Observabilidad y auditoría
- Log `scheduled messages sent` con la cantidad; un fallo deja un aviso con el id, nunca el texto.
- El mensaje enviado queda en la conversación como cualquier respuesta del autor.

## 11. Tests
- Dominio: límites de tiempo y texto.
- Integración `TestScheduled_SendsLaterAsItsAuthor`: idempotencia, edición con versión, permisos, cancelación,
  envío como autor, salto por respuesta del contacto y por conversación resuelta.
- Aislamiento: las cuatro operaciones y el trabajo `SystemJob`.
- Web: programar desde el editor, error que deja el texto, lista.

## 12. Criterios de aceptación
Los del §11 en verde y `make check` en verde.

## 13. Rollout
Sin flag: el botón aparece en el editor.

## 14. Clarificaciones
- Sale a nombre del autor, no de «Automático»: el cliente y el equipo lo leen como suyo, igual que si lo escribiera en
  ese momento.
- La hora es la del navegador de quien programa, como Posponer y los recordatorios.

## 15. Preguntas abiertas
Ninguna: decididas con la mejor opción según la regla de Diego de seguir sin preguntar entre partes.

## 16. Notas de implementación
- `ActAs` lo implementa el módulo tenancy con `ResolveMember`; solo lo usa este trabajo.
- El cierre automático (0082) no cierra una conversación con mensajes programados esperando.
