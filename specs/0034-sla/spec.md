# 0034 · SLA básico

**Estado:** Approved · **Módulo dueño:** `sla` (nuevo) · **Fecha:** 2026-12-19

## 1. Problema

Hoy nadie sabe qué conversación está por quedar mal con un cliente. Los informes (spec 0033) dicen cuánto se tardó, pero después. Un supervisor necesita ver **antes** de que pase que una conversación de un cliente importante lleva 25 de los 30 minutos prometidos sin respuesta, y el equipo necesita enterarse cuando se incumplió.

En Chatwoot el SLA es de pago, no se puede editar ni quitar, se aplica solo con reglas, no se pausa cuando se espera al cliente y su tasa de cumplimiento cuenta como cumplidos los que siguen corriendo (`docs/research/chatwoot-sla.md` §6).

## 2. Objetivos / No objetivos

**Objetivos**
- Políticas con hasta tres objetivos: **primera respuesta**, **siguiente respuesta** y **resolución**, con opción de contar solo el horario laboral de la bandeja.
- Aplicarlas con una **acción de regla** (spec 0031) y **a mano** desde la conversación.
- Mostrar en la lista y en la conversación el objetivo más urgente: cuánto falta (ámbar) o cuánto hace que venció (rojo).
- Detectar el incumplimiento a tiempo, dejarlo en el historial, **avisar** y permitir que una regla reaccione.
- Una pestaña **SLA** en informes con cumplimiento, incumplimientos y su lista.

**No objetivos**
- Varias políticas a la vez en una conversación.
- Objetivos por canal o por cliente sin regla (se hacen con una regla).
- Avisos antes de vencer por correo o push (la etiqueta ámbar ya avisa en pantalla).
- Penalizaciones o contratos con clientes.

## 3. Actores, tenant y permisos

| Acción | admin | supervisor | agente |
|---|---|---|---|
| Crear, editar, archivar políticas | sí | no | no |
| Ver políticas | sí | sí | sí (nombre y objetivos, para entender la etiqueta) |
| Aplicar, cambiar o quitar el SLA de una conversación | sí | sí | no |
| Ver la etiqueta y el historial | quien ve la conversación | ídem | ídem |
| Pestaña SLA de informes | sí | sí | no |

Permisos nuevos: `sla.manage` (admin) y `sla.apply` (admin y supervisor). La pestaña usa `reports.read`. Todo dato lleva `tenant_id`; el tenant sale de la sesión.

## 4. Flujos

### Principal
1. El admin crea «Clientes empresa»: primera respuesta 15 min, siguiente respuesta 30 min, resolución 8 h, solo horario laboral.
2. Crea una regla: «al crear una conversación, si la prioridad es urgente, aplicar SLA Clientes empresa».
3. Entra un mensaje urgente. La regla aplica el SLA: se calculan los vencimientos con el horario de la bandeja.
4. En la lista, la conversación muestra «Primera respuesta en 12 min» en ámbar.
5. Nadie responde. Al vencer, la etiqueta pasa a «Primera respuesta vencida hace 1 min» en rojo, el historial dice «SLA incumplido: primera respuesta», se avisa a quien la tiene asignada y se disparan las reglas del evento «SLA incumplido».
6. Un agente responde: la primera respuesta queda como incumplida; empieza a contar la siguiente respuesta cuando el cliente vuelva a escribir.
7. Se resuelve: el SLA termina con su resultado (cumplido o incumplido, por objetivo).

### Alternativos y de fallo
- **A mano**: un supervisor abre la conversación y elige «Aplicar SLA → Clientes empresa». Puede cambiarlo o quitarlo; queda en el historial.
- **Ya aplicado**: aplicar otro reemplaza el actual desde ese momento; los incumplimientos ya registrados se conservan.
- **Política archivada**: no se puede aplicar; las conversaciones que la tienen siguen hasta terminar.
- **Sin horario en la bandeja** con «solo horario laboral»: cuenta todo el día (como hoy con las respuestas automáticas).
- **Reapertura**: ver §15, P4.
- **Pendiente o pospuesta**: ver §15, P5.

## 5. Reglas de negocio e invariantes

1. Una conversación tiene **a lo sumo un SLA activo** (constraint parcial único).
2. Una política tiene al menos un objetivo, cada uno entre 1 minuto y 30 días, y un nombre único en la empresa (sin distinguir mayúsculas).
3. **Al aplicar, la conversación copia los objetivos y el modo de horario** de la política. Editar la política no cambia los SLA ya aplicados (§15, P3).
4. **Vencimientos**:
   - Primera respuesta: desde el inicio del ciclo (creación o reapertura) o desde que se aplica, lo que sea posterior.
   - Siguiente respuesta: desde el primer mensaje sin responder del cliente después de una respuesta humana (la columna `awaiting_reply_since` de la spec 0033).
   - Resolución: desde el inicio del ciclo o la aplicación, lo que sea posterior.
   - Con «solo horario laboral», el vencimiento es el instante en que se acumulan N segundos dentro del horario de la bandeja (función inversa de `WorkingSeconds`). Un cambio de horario no mueve vencimientos ya calculados.
5. **Qué cuenta como respuesta**: lo mismo que en informes, un mensaje de una persona al cliente. Ni notas, ni respuestas automáticas, ni reglas.
6. **Cumplido** un objetivo si su evento llega antes del vencimiento; **incumplido** si vence antes. Un objetivo incumplido se registra **una vez** por ciclo y tipo (la siguiente respuesta, una vez por cada espera del cliente).
7. El SLA termina al **resolver** la conversación: cumplido si ningún objetivo se incumplió.
8. La **tasa de cumplimiento** cuenta solo los SLA terminados (a diferencia de Chatwoot).

## 6. Concurrencia e idempotencia

- Aplicar y quitar toman el lock de la conversación (`FOR UPDATE`), igual que el resto de cambios de conversación; el único parcial evita dos activos.
- La respuesta, la resolución y el mensaje del cliente actualizan vencimientos en la **misma transacción** del mensaje o del cambio de estado (puerto que llama `conversations`, como `UseAutomator`).
- El job `sla.check` (cada 30 s) toma los SLA con un vencimiento pasado y sin marcar con `FOR UPDATE SKIP LOCKED`, por empresa (empresas listadas desde `tenants`), registra el incumplimiento con `ON CONFLICT DO NOTHING` sobre (conversación, ciclo, tipo, espera) y encola aviso y reglas con `InsertTx` en la misma transacción.
- Repetir el job no duplica nada; dos jobs a la vez toman filas distintas.

## 7. Contratos

### API (OpenAPI, tag `sla`)

| Método y ruta | Qué hace | Permiso |
|---|---|---|
| `GET /api/v1/sla-policies` | lista (con archivadas si `?archived=true`) | miembro |
| `POST /api/v1/sla-policies` | crea | `sla.manage` |
| `PATCH /api/v1/sla-policies/{id}` | edita (`If-Match` con `version`) | `sla.manage` |
| `POST /api/v1/sla-policies/{id}/archive` · `/restore` | archiva o restaura | `sla.manage` |
| `PUT /api/v1/conversations/{id}/sla` | aplica o cambia (`policy_id`) | `sla.apply` |
| `DELETE /api/v1/conversations/{id}/sla` | quita | `sla.apply` |
| `GET /api/v1/reports/sla` | resumen y lista de incumplimientos del rango | `reports.read` |

- La conversación (lista y detalle) gana `sla`: política, objetivos con su vencimiento y su estado (`running`, `hit`, `missed`).
- Errores: 422 `invalid_targets`, `policy_archived`, `name_taken`; 409 `version_conflict`; 404 para otra empresa.

### Eventos
- `conversation_events` gana los tipos `sla_applied`, `sla_removed` y `sla_missed` (con el objetivo).
- Las reglas (spec 0031) ganan la acción `apply_sla` y, según §15 P7, el evento `sla_missed`.
- Notificaciones (spec 0030) ganan el motivo `sla_missed`.
- Tiempo real: `conversation.updated` como hoy, con el `sla` nuevo.

## 8. Datos

- `sla_policies` (tenant_id, id, name, description, first_response_seconds, next_response_seconds, resolution_seconds, business_hours, version, archived_at, created_by, timestamps). Único (tenant_id, lower(name)).
- `conversation_slas` (tenant_id, id, conversation_id, policy_id, objetivos copiados, business_hours, applied_at, applied_by_type/id, ended_at, outcome, `first_response_due_at`, `next_response_due_at`, `resolution_due_at`, `first_response_at`, `resolution_at`). Único parcial (tenant_id, conversation_id) WHERE ended_at IS NULL. Índice parcial por el vencimiento más próximo de los activos, para el job.
- `sla_misses` (tenant_id, conversation_sla_id, conversation_id, inbox_id, team_id, assignee_id, kind, due_at, missed_at, cycle, wait_started_at). Único (conversation_sla_id, kind, cycle, wait_started_at). Alimenta el informe.
- RLS en las tres. Retención: como las conversaciones.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Política | `sla_policies` sin edición (`db/schema.rb:1738`) | editable, archivable, con `version` | un error de configuración no obliga a borrar |
| Aplicación | `applied_slas` + `conversations.sla_policy_id`, no se quita (`db/schema.rb:183, 1056`) | `conversation_slas` con objetivos copiados; se cambia o quita con historial | marcar a mano y corregir |
| Cómo se aplica | solo regla (`automation/constants.js:831`) | regla y a mano | urgencias que ninguna regla prevé |
| Incumplimiento | `sla_events` (`db/schema.rb:1721`) | `sla_misses` + evento en el historial | informe y historial con la misma fuente |
| Cumplimiento | cuenta los que siguen corriendo | solo los terminados | número honesto |
Fuente: `docs/research/chatwoot-sla.md`.

## 9. UX

- **Ajustes → SLA** (admin): lista con nombre, objetivos («15 min · 30 min · 8 h») y horario laboral; crear y editar en un diálogo con minutos u horas; archivar. Texto que explica que se aplican con una regla, con un enlace a crear la regla.
- **Lista de conversaciones**: etiqueta compacta con el objetivo más urgente: «1.ª resp. 12 min» en ámbar, «1.ª resp. vencida 3 min» en rojo, con el nombre del objetivo completo en el tooltip. Se actualiza cada minuto en el navegador, sin pedir nada al servidor.
- **Filtro y orden** en la lista: «SLA en riesgo» (vencidos y los que vencen en menos de 15 min) y orden «vence antes».
- **Conversación**: la misma etiqueta en la cabecera; menú «SLA» para aplicar, cambiar o quitar (admin y supervisor); en el panel lateral los tres objetivos con vencimiento y estado; líneas en el historial.
- **Reglas**: acción «Aplicar SLA» con selector de política.
- **Informes → SLA**: cumplimiento (de los terminados), incumplimientos, conversaciones con SLA, por política y con los mismos filtros de bandeja, equipo y agente; lista de incumplimientos ordenada por fecha con enlace a la conversación; CSV.
- Estados: cargando, vacío («Aún no hay políticas»), error con reintento. Textos en es y en; la pantalla de ajustes y la pestaña cargan de forma diferida (bundle inicial ≤ 250 KB).

## 10. Observabilidad y auditoría

- Métricas: `omni.sla.misses` (por objetivo), `omni.sla.check.duration`, `omni.sla.check.lag` (antigüedad del vencimiento más viejo sin procesar).
- Logs sin contenido de mensajes; ids y objetivos.
- Historial de la conversación: aplicado, cambiado, quitado (con quién) e incumplido.

## 11. Tests

- **Unitarios**: cálculo de vencimientos con y sin horario (cruces de medianoche, fines de semana, zona de la bandeja), objetivo más urgente, validación de políticas.
- **Integración**: regla que aplica; respuesta a tiempo (cumplido); vencimiento (incumplido una sola vez, aviso, evento); siguiente respuesta por cada espera; resolución termina el SLA; editar la política no cambia los aplicados; job como `omni_app` (RLS).
- **Concurrencia**: dos aplicaciones a la vez dejan un SLA activo; dos jobs a la vez registran cada incumplimiento una vez; respuesta y job en el mismo instante.
- **Aislamiento**: las operaciones nuevas, el job `sla.check` como SystemJob y las tres tablas en `tests/isolation`.
- **Web**: dominio de la etiqueta, páginas de ajustes, menú de la conversación, pestaña de informes.
- **E2E**: el admin crea una política y una regla, entra un mensaje, se ve la etiqueta; un supervisor la quita a mano.

## 12. Criterios de aceptación

- [ ] Dada una política de primera respuesta de 15 min aplicada por regla, cuando nadie responde en 15 min, entonces la conversación muestra el incumplimiento, el historial lo registra una vez, quien la tiene asignada recibe el aviso y el informe lo cuenta.
- [ ] Dada la misma política con «solo horario laboral», cuando el mensaje llega fuera de horario, entonces el vencimiento cae 15 min después de la apertura.
- [ ] Dado un SLA en curso, cuando un agente responde a tiempo, entonces la primera respuesta queda cumplida y la etiqueta pasa a la siguiente respuesta cuando el cliente escribe.
- [ ] Dado un supervisor, cuando quita el SLA de una conversación, entonces deja de verse la etiqueta y el historial dice quién lo quitó.
- [ ] Dado un agente, cuando intenta aplicar un SLA por la API, entonces recibe 403.
- [ ] La tasa de cumplimiento no cuenta los SLA que siguen corriendo.

## 13. Rollout

- Sin flag: la pantalla aparece con el permiso. Migración aditiva (tres tablas, tipos de evento y motivo de aviso nuevos).
- Ninguna conversación existente recibe un SLA.

## 14. Clarificaciones

- P: ¿Las 8 recomendaciones de §15? → R: «Sí a las dos» (fusionar el arreglo de pospuestas y aprobar las 8) (Diego, 2026-12-19).

## 15. Preguntas abiertas

1. **P1 · Objetivos.** El roadmap decía «primera respuesta y resolución». → Recomiendo también **siguiente respuesta**: en chat es lo que más se siente («me contestaron una vez y después nada») y la columna que la mide ya existe desde informes.
2. **P2 · Cómo se aplica.** → Recomiendo **regla y a mano** (admin y supervisor). Sin SLA por defecto por bandeja: una regla «al crear en la bandeja X» lo hace igual y queda a la vista.
3. **P3 · Editar una política.** Chatwoot no deja. → Recomiendo **permitir editar**, y que las conversaciones que ya la tienen **mantengan los objetivos con que se aplicó**; los cambios valen para las nuevas.
4. **P4 · Reapertura.** → Recomiendo que al reabrir una conversación resuelta **el mismo SLA vuelva a empezar** con objetivos nuevos de primera respuesta y resolución, contados desde la reapertura, conservando lo del ciclo anterior en el informe.
5. **P5 · Pendiente y pospuesta.** Chatwoot no pausa. → Recomiendo **pausar la resolución** mientras la conversación está pendiente o pospuesta (se espera al cliente o a una fecha), y no pausar la primera ni la siguiente respuesta, que solo corren cuando el cliente espera.
6. **P6 · A quién se avisa.** → Recomiendo avisar del incumplimiento a **quien la tiene asignada**; si no tiene dueño, a los **supervisores y admins miembros de la bandeja**. Por campana, push y correo según las preferencias de la spec 0030. Sin aviso previo al vencimiento (la etiqueta ámbar cumple ese papel).
7. **P7 · Reglas que reaccionan.** → Recomiendo agregar el evento **«SLA incumplido»** a las reglas, con el objetivo como condición, para poder subir la prioridad, reasignar o avisar por nota.
8. **P8 · Informe.** El backlog dejaba el informe de SLA para después. → Recomiendo incluir ya una **pestaña SLA básica** (cumplimiento, incumplimientos, conversaciones, lista ordenada y CSV): sin ella no se sabe si el SLA sirve.

## 16. Notas de implementación

Decisiones tomadas al implementar, que cambian o precisan la spec:

- **Triggers y job, no un puerto en `conversations`.** Un trigger sobre `conversations` (cambios de estado, del ciclo, de la primera respuesta y de la espera del cliente) marca el SLA como pendiente de revisar, abre y cierra las esperas (`sla_waits`) y las pausas (`sla_pauses`), cierra el SLA al resolver y abre uno nuevo de la misma política al reabrir, todo en la misma transacción del cambio. Así ningún camino de escritura (bandeja, reglas, acciones masivas, canales, pospuestas) se olvida de avisar.
- **Vencimientos calculados por el job.** El job `sla.check` corre cada **15 s** (no 30) y es el único que calcula vencimientos y estados con la función pura `Evaluate`; los incumplimientos se registran con `ON CONFLICT DO NOTHING` y cada uno nuevo escribe la línea `sla_missed` del historial, que avisa y dispara reglas. Un vencimiento puede tardar hasta 15 s en aparecer después de un cambio; la etiqueta del navegador cuenta hacia atrás por su cuenta.
- **Empresas desde `tenants`.** Igual que en informes y en las pospuestas, el job lista las empresas desde `tenants` y trabaja cada una dentro de `WithTenant` (probado como `omni_app`).
- **Tablas.** Además de `sla_policies`, `conversation_slas` y `sla_misses`, hay `sla_waits` y `sla_pauses`. Un incumplimiento es único por (SLA aplicado, objetivo, inicio de la espera); para primera respuesta y resolución el inicio es fijo.
- **«SLA en riesgo».** Es el filtro `sla=at_risk` de la lista de conversaciones: un objetivo incumplido o que vence en 15 min y que todavía espera a la empresa (sin primera respuesta, con el cliente esperando o sin resolver). El módulo `sla` da la lista de ids (hasta 500) por el puerto que usa `conversations`. El orden «vence antes» se aplica dentro de esa vista, en el navegador.
- **Condición de objetivo.** El evento `sla_missed` de las reglas trae el objetivo incumplido; la condición `sla_target` solo vale con ese evento. La acción `apply_sla` corre antes que los demás pasos de la regla, y una política archivada o inexistente se salta con el motivo `unknown_policy` y marca la regla como rota.
- **Aviso sin dueño.** Sin persona asignada, el aviso va a supervisores y admins que son **miembros** de la bandeja.
- **Historial en la web.** Las líneas `sla_applied`, `sla_removed` y `sla_missed` quedan en `conversation_events` (y el aviso y las reglas las usan), pero la web todavía no muestra el historial de eventos de una conversación (pendiente desde la spec 0024).
- **E2E.** El recorrido del navegador cubre crear, archivar y restaurar una política y la pestaña SLA de informes; aplicar por regla, el incumplimiento, el aviso, la reapertura y quitar a mano están cubiertos por pruebas de integración contra PostgreSQL.
- **Guía de prueba local:** `docs/guides/sla/README.md`.
