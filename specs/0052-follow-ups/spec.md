# 0052 · Seguimientos: recordatorios, posponer y reglas que esperan

**Estado:** Approved · **Módulo dueño:** notifications (recordatorios); cambios en conversations (posponer) y automations (reglas que esperan) · **Depende de:** 0030, 0031, 0034, 0039 · **Fecha:** 2026-12-26

> Referencias: [chatwoot-follow-ups](../../docs/research/chatwoot-follow-ups.md) (cómo lo resuelve Chatwoot v4.21.0), [ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md) (punto 1 del orden), [0030 notificaciones](../0030-notifications/spec.md), [0031 reglas](../0031-automation-rules/spec.md). Solo comportamiento; no se copia código de Chatwoot.

## 1. Problema
Un agente promete «te escribo el jueves con el presupuesto» y omni no le ayuda a cumplirlo: no hay recordatorios, una persona no puede posponer una conversación (solo una regla puede) y las reglas no saben reaccionar a «el cliente lleva 24 h sin contestar» ni a «nadie del equipo respondió en 2 h». Esos seguimientos se pierden o dependen de la memoria de cada uno.

## 2. Objetivos / No objetivos
**Objetivos**
1. **Recordatorios por conversación**: hora, nota corta y para quién (uno mismo u otro miembro con acceso). A la hora llega un aviso por la campana, el correo y el push de la 0030, según las preferencias de esa persona.
2. Opción **«solo si el cliente no responde antes»**: si el cliente escribió después de crear o cambiar el recordatorio, a la hora se cancela sin aviso.
3. **Mis recordatorios**: pendientes y vencidos de la persona, con acceso a la conversación; marcar hecho, cambiar la hora, borrar.
4. **Posponer desde la conversación** para personas: una hora, mañana, el lunes, una fecha, o **hasta que el cliente responda**.
5. **Reglas que esperan**: dos eventos nuevos, «Sin respuesta del equipo durante…» y «El cliente no responde durante…», con una espera de 10 minutos a 30 días. La regla actúa una sola vez por episodio y solo si al vencer el episodio sigue y las condiciones se cumplen.

**No objetivos**
- Tareas con estados, prioridad o tablero (el Kanban del punto 8 del plan 07).
- Recordatorios repetidos («cada lunes») y recordatorios sin conversación.
- Mandar un mensaje al cliente a una hora (mensajes programados): con «El cliente no responde durante…» y la acción «Enviar mensaje» se cubre el caso más común.
- Esperas en los demás eventos de regla.

## 3. Actores, tenant y permisos
- **Miembro del inbox** (`conversations.write`): crea recordatorios en las conversaciones que ve, para sí o para otro miembro que también tenga acceso a esa conversación; pospone conversaciones activas.
- **La persona del recordatorio**: lo ve, lo cambia, lo marca hecho o lo borra. Quien lo creó para otro también puede cambiarlo o borrarlo. Nadie más lo ve.
- **Administrador** (`automations.manage`): crea reglas con los eventos nuevos.
- El tenant sale de la sesión; los jobs lo toman de los metadatos del job (InsertTx), nunca de sus argumentos.

## 4. Flujos
### Recordatorio
1. En la conversación, menú «Recordarme» o atajo `R`: opciones rápidas (en 1 hora, en 3 horas, mañana a las 9, el lunes a las 9, otra fecha), nota opcional, «para» (yo por defecto) y la casilla «solo si el cliente no responde antes».
2. Se guarda y aparece en la sección «Recordatorios» del panel de la conversación y en «Mis recordatorios».
3. A la hora, un job lo marca vencido y crea el aviso con motivo `reminder` para su persona. El aviso abre la conversación. La conversación no cambia.
4. La persona lo marca hecho, lo pospone (nueva hora) o lo borra.

### Posponer
1. En la cabecera, «Posponer»: opciones rápidas y «hasta que el cliente responda». La conversación pasa a `snoozed` (0031 §5.3) con la hora o sin ella.
2. A la hora, o con un mensaje del cliente, vuelve a abierta. «Reabrir» la saca a mano.

### Reglas que esperan
1. El administrador elige el evento «El cliente no responde durante…» y una espera (por ejemplo 24 h), condiciones y acciones (por ejemplo «Enviar mensaje: ¿pudiste ver el presupuesto?»).
2. Cada mensaje de una persona del equipo a esa conversación arma la espera; un mensaje del cliente termina el episodio.
3. Al vencer, si el último mensaje sigue siendo del equipo y las condiciones se cumplen, la regla actúa (como cualquier regla: historial, límite por hora, profundidad).
4. «Sin respuesta del equipo durante…» es lo contrario: arma con un mensaje del cliente que deja la conversación esperando y termina con la primera respuesta de una persona del equipo, de una regla o del asistente.

### Fallos
- La persona del recordatorio perdió el acceso a la conversación: al vencer se descarta sin aviso (`skipped`, motivo `no_access`).
- La conversación se borró: el recordatorio se borra con ella.
- Una hora en el pasado o a más de un año: `422`.
- Posponer una conversación resuelta: `409`.
- El job que dispara reglas muere mientras actúa: nunca se repite (§6).

## 5. Reglas de negocio e invariantes
1. Un recordatorio vence entre 5 minutos y 365 días después de crearlo o cambiarlo. La nota tiene como mucho 500 caracteres y nunca la ve el cliente.
2. Como mucho 20 recordatorios pendientes por persona y conversación, y 500 por persona.
3. Estados: `pending` → `due` (avisado) → `done`; `pending` → `cancelled` (el cliente respondió con la casilla marcada). Borrar lo elimina. Cambiar la hora de uno `due`, `done` o `cancelled` lo vuelve `pending` y renueva `armed_at`.
4. «Mañana a las 9» y «el lunes a las 9» los calcula el navegador en la hora local de la persona; el servidor recibe y guarda la hora exacta.
5. El aviso no reabre la conversación ni cambia su dueño.
6. Un aviso por recordatorio: el motivo `reminder` no se agrupa con los de «nuevo mensaje» y no lo tapa uno nuevo (como `assigned` y `mention`, 0030 §5.3).
7. Posponer «hasta que el cliente responda» deja `snoozed_until` vacío; el job de despertar la ignora.
8. Espera de una regla: entre 10 minutos y 30 días, en minutos. Solo los dos eventos nuevos la tienen, y para ellos es obligatoria.
9. Episodio «el cliente no responde»: empieza con el último mensaje saliente de una persona (no notas, no reglas ni asistente) y lo identifica la posición de ese mensaje; termina con un mensaje del cliente. Cada mensaje nuevo de una persona mueve la hora (la espera cuenta desde el último).
10. Episodio «sin respuesta del equipo»: empieza con el primer mensaje del cliente después de la última respuesta del equipo y lo identifica su posición; termina con un mensaje saliente de una persona, una regla o el asistente. Mensajes nuevos del cliente no mueven la hora.
11. Al vencer se vuelve a calcular el episodio con los mensajes de ese momento; si cambió, `skipped` (`episode_moved`). Luego se evalúan las condiciones como en la 0031.
12. Una espera vencida hace más de 3 días (tras una caída) no actúa (`expired`).
13. Desactivar o cambiar el evento o la espera de una regla descarta sus esperas armadas.
14. Las conversaciones resueltas no arman esperas y una conversación resuelta al vencer da `skipped` (`resolved`), salvo que la condición de estado de la regla pida resueltas.

## 6. Concurrencia e idempotencia
- **Crear recordatorio**: `client_id` opcional (único por persona) para reintentos del navegador.
- **Vencer recordatorios**: job periódico con `FOR UPDATE SKIP LOCKED` sobre `pending AND due_at <= now()`; marca `due` y crea el aviso en la misma transacción. Dos workers no avisan dos veces: el aviso usa el id del recordatorio como `EventID` (0030 §6).
- **Cancelar por respuesta**: lo decide el mismo job al vencer, comparando el último mensaje del cliente con la hora en que se armó el recordatorio (`armed_at`). No hay carrera con el mensaje: el job lee lo que ya se guardó, y un mensaje que llega un instante después del aviso ya no cuenta, igual que si hubiera llegado después de la hora.
- **Armar esperas de reglas**: tabla con clave única `(rule_id, conversation_id, episode_seq)`; `INSERT … ON CONFLICT DO UPDATE SET due_at = excluded.due_at WHERE status='pending' AND kind='no_customer_reply'` (solo ese evento mueve la hora).
- **Disparar esperas**: el job toma filas vencidas con `SKIP LOCKED`, las pasa a `executing` y llama a la evaluación de la 0031 con un `EventID` derivado de la fila (`uuidv5(fila)`). La 0031 ya reclama `(rule, event)` en la transacción de sus acciones, así que un reintento no actúa dos veces. Una fila `executing` cuyo job murió no se vuelve a tomar; un contador la muestra.
- **Posponer**: bajo el lock de la conversación (0031 §5.3); repetir la misma hora no hace nada.

## 7. Contratos
### API
- `GET /conversations/{id}/reminders` → los del usuario y los que creó para otros en esa conversación.
- `POST /conversations/{id}/reminders` `{due_at, note?, user_id?, only_if_no_reply?, client_id?}` → `201`. `403` sin acceso; `422` hora, nota o persona inválidas; `409` límite.
- `PATCH /reminders/{id}` `{due_at?, note?, status?: done|pending}` → `200`.
- `DELETE /reminders/{id}` → `204`.
- `GET /reminders?status=pending|due|done&cursor=` → «Mis recordatorios», con número, contacto e inbox de la conversación.
- `POST /conversations/{id}/snooze` `{until?: date-time}` → `200` con la conversación. `until` vacío = hasta que el cliente responda. `409` resuelta; `422` hora pasada o a más de 365 días.
- Reglas: `event` admite `no_team_reply` y `no_customer_reply`; `wait_minutes` (10–43 200) obligatorio con ellos y prohibido con los demás (`422`).
- Notificaciones: motivo `reminder` en avisos y preferencias (`types.reminder`).

### Realtime
- El `notification.changed` de la 0030 al usuario del recordatorio y a quien lo creó: el panel vuelve a pedir avisos y recordatorios (§16).
- La conversación pospuesta emite el `conversation.updated` de siempre.

## 8. Datos
- `reminders`: `id, tenant_id, conversation_id, user_id, created_by, due_at, note, only_if_no_reply, status, armed_at, notified_at, done_at, client_id, created_at, updated_at`. RLS por tenant. FK a conversaciones con `ON DELETE CASCADE`; FK compuesta a la membresía de la persona. Índices `(status, due_at) WHERE status='pending'`, `(tenant_id, user_id, status, due_at)`, `(conversation_id) WHERE status='pending'`. Únicos `(tenant_id, user_id, client_id)`.
- `automation_waits`: `id, tenant_id, rule_id, conversation_id, kind, episode_seq, due_at, status (pending|executing|executed|skipped), skip_reason, created_at, updated_at`. Único `(rule_id, conversation_id, episode_seq)`. Índice `(status, due_at)`.
- `automation_rules.wait_minutes int NULL` con un CHECK que lo exige para los dos eventos nuevos.
- CHECKs de eventos de regla y de motivos de notificación amplían su lista.
- Retención: recordatorios `done` o `cancelled` se borran a los 90 días; esperas terminadas a los 30 días.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Recordatorio | No existe | `reminders` con persona, nota y «solo si no responde» | Seguimientos sin tocar la conversación de todo el equipo |
| Posponer | `snoozed_until`, también «hasta la próxima respuesta» | Igual, ahora también para personas (antes solo reglas) | Paridad |
| Regla con espera | `execution_delay` en cualquier regla, episodio implícito por el tipo de mensaje, detrás de una marca de la cuenta | Dos eventos con nombre propio y la espera dentro | Claro para quien escribe la regla; sin marca oculta |
| Ejecución pendiente | Fila única por regla, conversación y episodio; `executing` nunca se repite | Igual, y además la 0031 reclama `(rule, event)` | Doble protección contra mensajes repetidos |

## 9. UX
- **Conversación**: botón «Posponer» en la cabecera (menú con opciones rápidas y fecha); «Recordarme» en el menú de acciones y atajo `R`; sección «Recordatorios» en el panel con cada uno (hora relativa, nota, para quién) y acciones hecho, cambiar hora y borrar. Un chip «Pospuesta hasta …» o «Pospuesta hasta que el cliente responda» en la cabecera.
- **Mis recordatorios**: página en la barra lateral, carga perezosa, pestañas Pendientes, Vencidos y Hechos; vacío con un texto que explica cómo crear uno.
- **Campana**: los avisos `reminder` dicen «Recordatorio» con un icono de reloj y abren la conversación; la nota se ve en el panel y en «Mis recordatorios» (el aviso no guarda textos, 0030 §5.13).
- **Preferencias**: fila «Recordatorios» (campana, correo y push activados por defecto).
- **Reglas**: en el editor, los dos eventos nuevos piden «durante» (número y unidad: minutos, horas, días). El historial de la regla muestra las esperas descartadas con su motivo.
- Todos los textos en es (tú) y en; la carga inicial sigue por debajo de 300 KB.

## 10. Observabilidad y auditoría
- Métricas: `omni_reminders_due_total`, `omni_reminders_cancelled_total`, `omni_automation_waits_total{outcome}`, `omni_automation_waits_stranded` (filas `executing` viejas).
- Logs sin la nota ni el texto de los mensajes.
- Auditoría (0050): crear y cambiar reglas ya se registra; la espera aparece en el diff.

## 11. Tests
- Unitarios: límites, transiciones de estado, episodios (`domain`).
- Integración: crear, vencer y avisar; cancelar por respuesta; posponer y despertar; las dos reglas que esperan, mover la hora, episodio terminado, reintento sin doble acción, `expired`.
- Concurrencia: dos workers sobre los mismos recordatorios vencidos; respuesta del cliente a la vez que vence.
- Aislamiento: tablas `reminders` y `automation_waits`, sus jobs y endpoints declarados en `tests/isolation`.
- Web: opciones rápidas en hora local.
- E2E: crear un recordatorio de 1 minuto y ver el aviso; posponer y reabrir.

## 12. Criterios de aceptación
- [ ] Dado un recordatorio para mí en 5 minutos, cuando llega la hora, entonces tengo un aviso con la nota que abre la conversación y la conversación no cambió.
- [ ] Dado un recordatorio «solo si el cliente no responde», cuando el cliente escribe antes, entonces se cancela y no hay aviso.
- [ ] Dado que creo un recordatorio para Ana, cuando vence, entonces le llega a Ana y no a mí.
- [ ] Dada una conversación abierta, cuando la pospongo hasta que el cliente responda, entonces queda pospuesta sin hora y vuelve a abierta con su próximo mensaje.
- [ ] Dada una regla «El cliente no responde durante 24 h → Enviar mensaje», cuando el equipo escribe y el cliente calla 24 h, entonces el mensaje sale una vez; si el cliente contesta antes, no sale.
- [ ] Dada una regla «Sin respuesta del equipo durante 2 h → Prioridad alta», cuando el cliente escribe y nadie responde en 2 h, entonces la prioridad sube una vez.

## 13. Rollout
Sin marca: las tablas nacen vacías y los eventos nuevos solo actúan en reglas creadas después. Dos PR: (1) recordatorios y posponer; (2) reglas que esperan.

## 14. Clarificaciones
Revisadas y aprobadas por la sesión con la regla de Diego «Continúa automáticamente» (2026-12-24):
- P1: ¿Recordatorio solo para uno mismo? → R: también para otro miembro con acceso a la conversación; cubre «que Ana llame el jueves» sin un módulo de tareas (2026-12-26).
- P2: ¿Al vencer se reabre la conversación? → R: no; solo el aviso. Para que vuelva a la bandeja está Posponer (2026-12-26).
- P3: ¿Qué zona horaria para «mañana a las 9»? → R: la del navegador de la persona, que es donde está; omni no guarda una zona por persona (2026-12-26).
- P4: ¿Espera en cualquier regla, como Chatwoot? → R: no; dos eventos con nombre propio, más fáciles de entender y de probar (2026-12-26).
- P5: ¿«Sin respuesta del equipo» termina con la respuesta de una regla o del asistente? → R: sí; el cliente ya recibió respuesta. «El cliente no responde» solo arma con mensajes de personas, para no perseguir respuestas automáticas (2026-12-26).
- P6: ¿Esperas vencidas tras una caída? → R: hasta 3 días tarde actúan; más, `expired` (2026-12-26).

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- Primera parte (recordatorios y posponer), 2026-12-26: los recordatorios viven en el módulo notifications, que ya tiene avisos, preferencias, correo y push.
- El tiempo real reutiliza `notification.changed` en vez de un evento propio: un cambio de recordatorio casi siempre va con uno de avisos y el panel vuelve a pedir los dos.
- «Solo si el cliente no responde» compara la posición del último mensaje del cliente con la de cuando se armó el recordatorio (`armed_seq`); se decide al vencer.
- Una persona que no es de la empresa en `user_id` da `404`, como cualquier id ajeno; un miembro que no ve la conversación da `422 reminder_person`.
- El job de recordatorios corre cada 30 segundos.
- Pendiente: el atajo de teclado `R` para «Recordarme».
- Reabrir ahora acepta también una conversación pospuesta (`reopenConversation`), con el evento `reopened` de siempre.
- Segunda parte (reglas que esperan), 2026-12-26: cada mensaje del cliente o de una persona del equipo avisa a automations (`message_stored`, no es un evento de regla), que arma la espera en la misma transacción si la empresa tiene reglas activas de ese evento.
- El episodio «el cliente no responde» se identifica por el primer mensaje de una persona después del último del cliente (no por el último): así las respuestas siguientes mueven la hora de la misma fila, como pide §6.
- El job de esperas corre cada 30 segundos, recorre las empresas (RLS no deja ver las esperas sin empresa) y cada una toma sus esperas vencidas con `SKIP LOCKED`.
- Arreglo de paso: la limpieza diaria del historial de reglas listaba las empresas desde `automation_runs` sin empresa, que con RLS no devuelve filas, así que nunca borraba nada. Ahora lista desde `tenants`, como las demás.
- Pendiente: mostrar las esperas descartadas en el historial de la regla (hoy se ven en la tabla `automation_waits`) y el contador de filas `executing` viejas como valor (hoy es un contador de fallos).
