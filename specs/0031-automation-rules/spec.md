# 0031 · Reglas automáticas, bienvenida y horario de atención

**Estado:** Approved · **Módulo dueño:** `automations` (nuevo), con cambios en `conversations`, `inboxes`, `replies` (acciones compartidas con las macros) y web · **Fecha:** 2026-12-19

## 1. Problema

Hoy todo lo repetitivo lo hace una persona: mandar a Facturación las conversaciones que hablan de facturas, marcar como urgente lo que escribe un cliente importante, saludar al cliente que escribe por primera vez, avisar fuera de horario de que se le responde al día siguiente. Las macros (0024) ayudan, pero alguien tiene que aplicarlas, una por una.

Las herramientas del rubro tienen **reglas**: «cuando pase esto, si se cumple aquello, hacer lo otro». Chatwoot las tiene, pero con fallas conocidas: condiciones encadenadas sin grupos, reintentos que repiten el mensaje al cliente, acciones a medias si una falla, sin orden entre reglas y sin forma de saber qué regla hizo qué ni de probarla antes de activarla.

Cómo lo hace Chatwoot y qué le falla: [docs/research/chatwoot-automations.md](../../docs/research/chatwoot-automations.md). El diseño de partida está en [02 §5](../../docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#5-reglas-automáticas-automation).

Backlog: Au1 (reglas por evento), Au2 (condiciones), Au3 (acciones), Au4 (clonar), In3 (bienvenida), In4 (horario y fuera de horario). Spec 0028 del índice de [0000](../0000-mvp-scope/spec.md).

## 2. Objetivos / No objetivos

**Objetivos**
- **Reglas de la empresa**: nombre, evento, condiciones, acciones, activa o no. Solo los administradores las crean y editan (§3).
- **Eventos** de conversación y de mensaje (P1).
- **Condiciones** en grupos «todas» o «alguna», validadas con esquema, sin código (P2).
- **Acciones** de una lista cerrada, las mismas que las macros más posponer y «asignar automáticamente» (P3).
- **Antibucles**: una regla nunca se dispara por lo que hizo ella misma, y las cadenas entre reglas tienen un límite (P4).
- **Una ejecución por regla y evento**, aunque el job se reintente. Ningún mensaje automático sale dos veces.
- **Orden** entre reglas y «no seguir con otras reglas» (P5).
- **Probar** una regla contra conversaciones recientes antes de activarla, sin cambiar nada (P6).
- **Registro visible**: una línea en la conversación («La regla “Facturas” asignó el equipo Facturación») y el historial de cada regla (P7).
- **Versión** por cada cambio de una regla; el registro dice qué versión actuó.
- **Clonar** una regla.
- **Bienvenida, horario de atención y mensaje fuera de horario** por bandeja, y «dentro o fuera de horario» como condición (P8).

**No objetivos** (cada uno con su sitio)
- Eventos de tiempo («sin respuesta en 30 minutos») y resolución automática por inactividad: con SLA (0029 del índice), que también usa el horario de esta spec.
- Acción «llamar a un webhook»: con la API pública y los webhooks salientes firmados (fase 5).
- Correo a un equipo y envío de la transcripción: cuando exista el canal de correo (0022 del índice).
- Condiciones sobre atributos personalizados: cuando existan (0024 del índice).
- Respuestas generadas por IA: fase 6.
- Reglas por bandeja con permisos propios: una regla puede limitarse a bandejas con una condición, y la gestionan los administradores.

## 3. Actores, tenant y permisos

- **Administrador**: crea, edita, ordena, activa, desactiva, clona, prueba y borra reglas; ve el historial de cada regla; configura bienvenida y horario de cada bandeja.
- **Supervisor y agente**: no ven la pantalla de reglas. Ven en la conversación qué regla hizo qué, como cualquier otro evento del historial.
- Todo es de una empresa (`tenant_id` de la sesión). Una regla solo ve y cambia conversaciones de su empresa.
- Las acciones respetan las mismas reglas que si las hiciera una persona: asignar solo a quien puede recibir conversaciones de esa bandeja, equipos de la empresa, etiquetas válidas, la ventana de 24 horas de WhatsApp.

## 4. Flujos

### Principal: una regla actúa

1. Pasa algo en una conversación: se crea, entra un mensaje del cliente, se asigna, se resuelve o se reabre.
2. En la misma transacción, conversaciones encola un trabajo de River «evaluar reglas» con el evento (id, tipo, conversación, origen y profundidad, §5.4). Si la transacción no se confirma, no hay trabajo.
3. El trabajo lee las reglas activas de ese evento en su orden. Para cada una:
   1. Si el evento lo causó esta misma regla, o la profundidad llegó al límite, la salta.
   2. Evalúa las condiciones contra la conversación como está ahora (con el mensaje del evento, si lo hay).
   3. Si se cumplen, en una transacción: bloquea la conversación, reclama la ejecución (`rule_id`, `event_id`) y aplica las acciones en orden. Si la ejecución ya estaba reclamada (un reintento), no hace nada.
   4. Las acciones dejan su línea en la conversación con la regla y la versión, y los eventos que producen llevan origen «regla X» y profundidad + 1.
   5. Si la regla tiene «no seguir con otras reglas», el trabajo se detiene ahí.
4. El registro de la regla guarda cada evaluación: actuó, no se cumplieron las condiciones, saltada por antibucle o por límite, o una acción no se pudo aplicar (con el motivo).

### Crear y probar una regla

1. El admin va a **Ajustes → Automatizaciones → Nueva regla**: nombre, evento, condiciones, acciones y, si quiere, «no seguir con otras reglas».
2. **Probar**: el servidor evalúa las condiciones contra las últimas 100 conversaciones de la empresa (para eventos de mensaje, contra su último mensaje del cliente) y muestra cuántas se cumplirían y, para las primeras 20, qué haría la regla. No cambia nada ni manda nada.
3. **Guardar**: la regla queda inactiva hasta que el admin la activa (o se guarda y activa en un paso). Cada guardado sube la versión.

### Bienvenida y fuera de horario

1. En **Ajustes → Bandejas → (bandeja) → Horario y respuestas automáticas** el admin define el horario por día (abierto todo el día, cerrado o de una hora a otra, con la zona horaria de la empresa o una propia de la bandeja), el mensaje de bienvenida y el mensaje fuera de horario.
2. **Bienvenida**: con el primer mensaje del cliente en una conversación nueva, si nadie del equipo le escribió antes.
3. **Fuera de horario**: con un mensaje del cliente fuera del horario, como mucho una vez por conversación y día, y no si alguien del equipo escribió en los últimos 5 minutos (como Chatwoot).
4. Se registran como cualquier acción automática (línea en la conversación, una vez por mensaje aunque el job se reintente).

### Alternativos y de fallo

- **La conversación cambió entre el evento y la evaluación** (otra persona la asignó): las condiciones se evalúan contra el estado actual, bajo el bloqueo de la conversación. Si ya no se cumplen, no actúa.
- **Una acción no puede aplicarse en esta conversación** (ventana de WhatsApp cerrada, la persona ya no está en la bandeja, el equipo se borró, la conversación ya está resuelta): esa acción se salta con su motivo en el registro y las demás se aplican.
- **Error de base de datos o caída del worker**: la transacción de la regla se deshace entera y River reintenta. La restricción única evita que un reintento repita lo que sí se confirmó.
- **Regla borrada o desactivada con trabajos en cola**: el trabajo lee las reglas al ejecutarse; una regla inactiva o borrada no actúa.
- **Regla editada con trabajos en cola**: actúa la versión vigente al evaluar, y el registro guarda esa versión.
- **Mensaje automático al cliente con el canal caído**: el mensaje se encola como cualquier envío (0012) y sigue su ciclo de entrega y reintentos; la regla ya actuó.

## 5. Reglas de negocio e invariantes

### 5.1 Eventos (P1)

| Evento | Cuándo | Qué no lo dispara |
|---|---|---|
| `conversation_created` | Se crea una conversación (entrante o saliente). | — |
| `message_received` | Entra un mensaje del cliente. | Mensajes del equipo, notas, mensajes automáticos. |
| `conversation_assigned` | Cambia la persona asignada o el equipo (a mano, por macro, por acción masiva, por asignación automática o por otra regla). | — |
| `conversation_resolved` | Se resuelve. | — |
| `conversation_reopened` | Se reabre (a mano o porque el cliente volvió a escribir). | — |

### 5.2 Condiciones (P2)

- Un **grupo raíz** «todas» o «alguna», con condiciones y como mucho un nivel de grupos dentro. Sin condiciones = siempre se cumple.
- Como mucho 20 condiciones por regla.
- Cada condición es `campo`, `operador` y `valor`, validados con un esquema por campo: un campo desconocido, un operador que no corresponde o un valor inválido es un 422 que nombra la condición.

| Campo | Operadores | Valor |
|---|---|---|
| Texto del mensaje (solo en `message_received`) | contiene alguna de, no contiene ninguna de, empieza con | lista de palabras o frases (sin distinguir mayúsculas ni acentos) |
| El mensaje tiene archivos (solo en `message_received`) | es | sí / no |
| Bandeja | es una de, no es ninguna de | bandejas de la empresa |
| Canal | es uno de | WhatsApp, Telegram, chat web, simulador |
| Estado | es uno de | abierta, pendiente, pospuesta, resuelta |
| Prioridad | es una de | ninguna, baja, media, alta, urgente |
| Etiquetas | tiene alguna de, no tiene ninguna de | etiquetas |
| Persona asignada | es una de, no tiene | personas de la empresa |
| Equipo | es uno de, no tiene | equipos de la empresa |
| Nombre, email o teléfono del contacto | contiene, empieza con, tiene, no tiene | texto |
| Horario de la bandeja | está | dentro / fuera de horario |
| Conversación nueva para el contacto | es | primera conversación del contacto sí / no |

- Una bandeja, persona, equipo o etiqueta borrada que aparezca en una condición hace que esa condición no se cumpla nunca, y la regla muestra el aviso «Condición rota» en la lista (sin borrar nada a escondidas).

### 5.3 Acciones (P3)

- Las de las macros (0024), con el mismo código y las mismas validaciones: enviar mensaje al cliente (con las variables de 0024), agregar nota interna, agregar y quitar etiquetas, cambiar prioridad, cambiar equipo, asignar a una persona o devolver a la cola, resolver.
- Y además: **posponer** (por una cantidad de horas o hasta el próximo horario de apertura de la bandeja) y **asignar automáticamente** (entregarla al reparto de 0027, que respeta capacidad y disponibilidad).
- De 1 a 10 acciones por regla; como mucho un «enviar mensaje» y una nota; «resolver» solo al final (igual que las macros).
- «Enviar mensaje» respeta la ventana de 24 horas de WhatsApp: fuera de ella se salta con motivo (no hay plantillas en reglas por ahora).

### 5.4 Antibucles (P4)

- Cada evento lleva **origen** (persona, contacto, sistema o regla con su id) y **profundidad** (0 si no lo causó una regla).
- Lo que hace una regla genera eventos con origen «regla X» y profundidad + 1.
- Una regla **nunca** se evalúa con un evento cuyo origen es ella misma.
- Con profundidad 3 ya no se evalúa ninguna regla: la cadena se corta y el registro lo dice.
- Además, una misma regla actúa como mucho **5 veces por conversación y hora**; pasado el límite se salta con motivo. Frena ciclos entre dos reglas que se alternan (A asigna, B devuelve).

### 5.5 Orden (P5)

- Las reglas tienen un orden único en la empresa, que el admin cambia (subir, bajar o arrastrar).
- Para un evento se evalúan en ese orden. «No seguir con otras reglas» detiene la evaluación de las siguientes **solo si esa regla actuó**.

### 5.6 Versiones y límites

- Cada guardado sube `version`. El registro de ejecución guarda la versión y una copia de las condiciones y acciones de esa versión, para que se pueda explicar lo que pasó aunque la regla haya cambiado.
- Como mucho 100 reglas por empresa. Nombre de 1 a 80 caracteres, único en la empresa.
- Clonar crea «Copia de …» inactiva, al final del orden.

### 5.7 Bienvenida y horario (P8)

- Horario por día de la semana: cerrado, abierto todo el día, o un tramo de apertura y cierre (el cierre después de la apertura; un tramo por día para empezar).
- Zona horaria: la de la empresa, o una propia de la bandeja.
- Sin horario configurado, la bandeja está siempre «dentro de horario».
- Bienvenida y fuera de horario se mandan con el mismo camino que un mensaje del equipo, con autor «sistema», y respetan la ventana de WhatsApp (un mensaje del cliente la abre, así que en la práctica siempre se pueden mandar).
- Texto de 1 a 1.000 caracteres, con las variables del contacto de 0024.

## 6. Concurrencia e idempotencia

- **Un evento, una evaluación por regla**: `automation_runs` con `UNIQUE (rule_id, event_id)` y `INSERT … ON CONFLICT DO NOTHING` dentro de la transacción de las acciones. Un reintento que encuentra la fila no hace nada.
- **Dos eventos de la misma conversación a la vez** (dos mensajes seguidos): cada regla bloquea la conversación (`SELECT … FOR UPDATE`) antes de evaluar y actuar, así que se aplican una detrás de otra contra el estado real.
- **Bienvenida y fuera de horario**: la bienvenida, una por conversación (`UNIQUE (conversation_id)` en su registro); fuera de horario, una por conversación y día en la zona de la bandeja (`UNIQUE (conversation_id, día)`).
- **Límite por hora** (§5.4): se cuenta en `automation_runs` dentro de la misma transacción bloqueada, sin contadores en memoria ni Valkey.
- **Encolado**: con `InsertTx` en la transacción del evento, nunca antes del commit. Nada de llamadas de red dentro de la transacción: un mensaje automático se encola para envío como cualquier otro (0012).
- **Orden y edición concurrente** de reglas: `version` con concurrencia optimista (409 si otro admin la cambió); reordenar es una operación atómica sobre la lista completa.

## 7. Contratos

### API (OpenAPI, prefijo `/api/v1`)

| Método y ruta | Qué hace | Errores |
|---|---|---|
| `GET /automations` | Lista de reglas en orden, con estado, versión, última ejecución y avisos de condición rota. | 403 |
| `POST /automations` | Crea una regla (inactiva salvo `active: true`). | 403, 409 `name_taken`, 422 `invalid_rule` (nombra la condición o acción), 422 `limit_reached` |
| `GET /automations/{id}` | Detalle con condiciones y acciones. | 403, 404 |
| `PUT /automations/{id}` | Reemplaza la regla; pide `version`. | 403, 404, 409 `version_conflict`, 409 `name_taken`, 422 |
| `PATCH /automations/{id}/active` | Activa o desactiva. | 403, 404 |
| `POST /automations/{id}/clone` | Copia inactiva al final. | 403, 404, 422 `limit_reached` |
| `DELETE /automations/{id}` | Borra la regla (el registro de sus ejecuciones se queda con su nombre hasta la retención). | 403, 404 |
| `PUT /automations/order` | Orden completo de las reglas. | 403, 422 `invalid_order` |
| `POST /automations/test` | Prueba una regla sin guardarla (P6): cuántas de las últimas 100 conversaciones se cumplirían y qué haría con las primeras 20. | 403, 422 |
| `GET /automations/{id}/runs` | Historial de la regla, con cursor (30 días). | 403, 404 |
| `GET /inboxes/{id}/auto-replies` y `PUT` | Horario, zona horaria, bienvenida y fuera de horario de la bandeja. | 403, 404, 422 |

### Eventos internos

- `automation.evaluate` (job River, cola `automations`): `event_id`, tipo, conversación, mensaje si lo hay, origen y profundidad. Único por `event_id`.

### Realtime

- Ninguno nuevo: lo que hacen las reglas ya emite los eventos de conversación y mensaje de siempre, y la línea del historial llega con el resto del timeline.

## 8. Datos

- `automation_rules`: `tenant_id`, `id`, `name`, `description`, `event`, `conditions` (jsonb validado), `actions` (jsonb validado), `position`, `stop_after_match`, `active`, `version`, `created_by`, `updated_by`, fechas. `UNIQUE (tenant_id, name)`, `UNIQUE (tenant_id, position) DEFERRABLE`.
- `automation_runs`: `tenant_id`, `id`, `rule_id` (sin FK estricta, para conservar el registro de reglas borradas), `rule_name`, `rule_version`, `rule_snapshot` (jsonb), `event_id`, `event`, `conversation_id`, `depth`, `outcome` (`acted`, `no_match`, `skipped_loop`, `skipped_depth`, `skipped_rate`), `details` (jsonb: resultado de cada acción, con motivo si se saltó), `created_at`. `UNIQUE (rule_id, event_id)`. Índices por regla y fecha, y por conversación y fecha.
- `conversation_events.actor_type` y `messages.sender_type` aceptan `automation`; `actor_id` es el id de la regla. Columna `automation_depth smallint` en los eventos que la necesitan.
- `inbox_hours`: `tenant_id`, `inbox_id`, `weekday`, `mode` (`closed`, `all_day`, `range`), `opens_at`, `closes_at`. `inboxes` suma `time_zone` (nulo = el de la empresa), `greeting_message`, `out_of_office_message`.
- `auto_reply_sends`: `tenant_id`, `conversation_id`, `kind` (`greeting`, `out_of_office`), `day`, `message_id`. `UNIQUE (conversation_id, kind, day)` (el día de la bienvenida es fijo).
- RLS en todas. Retención: `automation_runs` 30 días, barrido diario.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Regla | `automation_rules`: evento, condiciones y acciones en JSON, activa (`app/models/automation_rule.rb:1-24`) | Igual, más orden, «no seguir», versión | Saber qué regla gana y qué versión actuó. |
| Condiciones | Cadena con AND/OR por condición (`conditions_filter_service.rb:28-110`) | Grupos «todas»/«alguna», un nivel, esquema por campo | «A y (B o C)» se puede escribir y se lee igual que se evalúa. |
| Antibucle | Ignora eventos causados por cualquier regla (`automation_rule_listener.rb:96-108`) | Origen y profundidad; nunca la misma regla; corte a 3; 5 por hora | Permite cadenas útiles sin ciclos infinitos. |
| Ejecución | Acción por acción, sigue si una falla, sin clave (`action_service.rb:9-21`) | Una por regla y evento, en una transacción | Sin mensajes repetidos ni reglas a medias. |
| Registro | Ninguno visible | Línea en la conversación e historial por regla | Responder «¿por qué pasó esto?». |
| Bienvenida y fuera de horario | Columnas de la bandeja y `working_hours` (`app/models/inbox.rb:17-24`, `app/models/working_hour.rb:23-60`) | Igual, con registro único por conversación y día | Sin duplicados con reintentos. |

## 9. UX

Diseño como libredesk: una lista simple y un editor en una sola página, sin asistentes.

- **Ajustes → Automatizaciones** (solo admins): lista en orden con nombre, evento, si está activa (interruptor), última vez que actuó y aviso «Condición rota» si corresponde. Acciones por fila: editar, clonar, ver historial, borrar. Botones para subir y bajar (y arrastrar con el ratón). Estado vacío con dos ejemplos que se crean con un clic: «Saludar fuera de horario» y «Facturas al equipo de Facturación» (inactivos).
- **Editor**: nombre y descripción; «Cuando…» (evento); «Si…» (grupo «todas»/«alguna» con condiciones y un nivel de subgrupos; cada condición con campo, operador y valor con selectores de la empresa); «Entonces…» (las mismas filas de acciones que el editor de macros); «No seguir con otras reglas si esta actúa». Botones **Probar** y **Guardar**.
- **Probar**: panel con «Se cumpliría en 12 de las últimas 100 conversaciones» y, para las primeras, el número, el contacto y lo que haría.
- **Historial de la regla**: lista con fecha, conversación (enlace), resultado y detalle de cada acción («Asignó a Ana», «Saltó: ventana de 24 h cerrada»).
- **Conversación**: línea del historial «La regla “Facturas” asignó el equipo Facturación», con enlace a la regla para los admins. Mensajes automáticos al cliente con una marca «Automático».
- **Bandeja → Horario y respuestas automáticas**: tabla de días, zona horaria, bienvenida y fuera de horario, con vista previa del texto.
- Todo carga aparte del paquete inicial (presupuesto de 250 KB: hoy 249,9 KB).
- i18n es/en; nada de texto literal en `.tsx`.

## 10. Observabilidad y auditoría

- Métricas: `omni.automations.evaluated` (por evento y resultado), `omni.automations.actions` (por tipo y resultado), `omni.automations.loop_cut`, `omni.automations.duration`, `omni.auto_replies.sent` (por tipo).
- Logs con ids (regla, evento, conversación), nunca el texto de mensajes ni de las condiciones.
- Auditoría: crear, editar (con versión), activar, desactivar, ordenar, clonar y borrar reglas; cambios de horario y respuestas automáticas.

## 11. Tests

- **Unitarios**: validación del esquema de condiciones (cada campo y operador, grupos, límites), evaluación de condiciones (acentos y mayúsculas, listas vacías, horario con zona horaria y cambio de día), antibucle (misma regla, profundidad, límite por hora), orden y «no seguir», horario (cerrado, todo el día, tramo, zona de la bandeja).
- **Integración**: cada evento dispara las reglas correctas; una regla asigna, etiqueta y manda un mensaje en una transacción; un reintento del job no repite nada; acción saltada por la ventana de WhatsApp con motivo; regla editada con trabajos en cola actúa con la versión vigente; bienvenida una vez; fuera de horario una vez por día; prueba de regla sin cambios en la base.
- **Concurrencia**: 20 mensajes del cliente a la vez con una regla de «enviar mensaje» limitada → los mensajes automáticos respetan el límite por hora; dos reglas que se alternan (A asigna, B devuelve) se cortan por el límite; dos workers con el mismo evento → una ejecución.
- **Aislamiento de tenant** (`tests/isolation`): todos los endpoints nuevos, el job `automation.evaluate` (una regla de una empresa nunca se evalúa con eventos de otra), y las tablas nuevas con RLS. Una condición o acción que nombra una bandeja, equipo o persona de otra empresa es un 422.
- **E2E**: el admin crea la regla «si el mensaje contiene “factura”, poner la etiqueta facturación y asignar el equipo», la prueba, la activa; el contacto escribe; la conversación muestra la etiqueta, el equipo y la línea de la regla. Bienvenida con el primer mensaje de un contacto nuevo.

## 12. Criterios de aceptación

- [ ] Dado una regla activa «mensaje recibido, contiene “factura” → etiqueta y equipo», cuando el cliente escribe «Necesito mi factura», entonces la conversación tiene la etiqueta y el equipo, y una línea dice qué regla lo hizo.
- [ ] Dado el mismo evento procesado dos veces por un reintento, entonces la regla actuó una sola vez y el cliente recibió un solo mensaje automático.
- [ ] Dado una regla A que asigna y una B que devuelve a la cola con el evento «asignada», entonces la cadena se corta y el historial de ambas dice por qué.
- [ ] Dado dos reglas que se cumplen y la primera tiene «no seguir», cuando la primera actúa, entonces la segunda no se evalúa.
- [ ] Dado una regla nueva, cuando el admin pulsa Probar, entonces ve en cuántas de las últimas 100 conversaciones se cumpliría y qué haría, y nada cambió.
- [ ] Dado una acción que no se puede aplicar (ventana cerrada), entonces las demás se aplican y el historial muestra el motivo.
- [ ] Dado una bandeja con horario de 9 a 18 y mensaje fuera de horario, cuando el cliente escribe a las 22 dos veces, entonces recibe un solo aviso ese día.
- [ ] Dado un agente, cuando abre Ajustes, entonces no ve Automatizaciones, y la API responde 403.

## 13. Rollout

- Migración con las tablas nuevas y los valores `automation` en `actor_type` y `sender_type`. Sin datos que migrar.
- Cola River nueva `automations` con concurrencia acotada, para que reglas lentas no frenen la ingesta.
- Sin feature flag: sin reglas ni respuestas automáticas configuradas, nada cambia.
- Guía local: `docs/guides/automations/README.md` con los pasos para crear, probar y ver actuar una regla con el WhatsApp falso, y para probar el horario cambiando la zona horaria de la bandeja.

## 14. Clarificaciones

- 2026-12-19 · Diego aprobó las 8 recomendaciones de §15 tal como están («Aprobar las 8»):
  - P1 → eventos: conversación creada, mensaje recibido del cliente, asignada (persona o equipo), resuelta y reabierta. Los de tiempo, con SLA.
  - P2 → condiciones en un grupo «todas» o «alguna» con un nivel de subgrupos.
  - P3 → las acciones de las macros, más posponer y asignar automáticamente.
  - P4 → nunca por lo que hizo la misma regla, corte a profundidad 3 y 5 veces por conversación y hora.
  - P5 → orden explícito y «no seguir con otras reglas si esta actúa».
  - P6 → botón Probar contra las últimas 100 conversaciones; reglas nuevas inactivas.
  - P7 → línea en la conversación e historial de 30 días por regla.
  - P8 → bienvenida, horario y fuera de horario como opciones de la bandeja, y el horario también como condición.

## 15. Preguntas abiertas

Respondidas el 2026-12-19 (§14). Se dejan para referencia.

> PREGUNTA P1: ¿Qué eventos incluimos? **Recomiendo:** conversación creada, mensaje recibido del cliente, conversación asignada (persona o equipo), resuelta y reabierta. Chatwoot tiene un «conversación actualizada» genérico que se dispara con cualquier cambio y confunde; preferimos eventos con nombre. Los de tiempo («sin respuesta en 30 minutos») van con SLA.

> PREGUNTA P2: ¿Cómo escribimos las condiciones? **Recomiendo:** un grupo «todas» o «alguna» con un nivel de subgrupos, para poder escribir «bandeja Soporte y (contiene factura o contiene pago)». Chatwoot encadena AND y OR uno detrás de otro, sin paréntesis, y no se entiende qué se evalúa primero. Los campos de la tabla de §5.2, con el texto sin distinguir mayúsculas ni acentos.

> PREGUNTA P3: ¿Qué acciones? **Recomiendo:** las mismas de las macros (mensaje con variables, nota, etiquetas, prioridad, equipo, asignar o devolver, resolver), con el mismo código, más posponer y «asignar automáticamente» con el reparto de 0027. Webhook, correo a un equipo y transcripción, más adelante (§2).

> PREGUNTA P4: ¿Cómo evitamos los bucles? **Recomiendo:** una regla nunca se dispara por lo que hizo ella misma; las cadenas entre reglas se cortan a la profundidad 3; y una regla actúa como mucho 5 veces por conversación y hora. Chatwoot directamente ignora cualquier evento causado por una regla, lo que es seguro pero impide cadenas útiles (por ejemplo, una regla que asigna equipo y otra que reacciona a «asignada al equipo Ventas»).

> PREGUNTA P5: ¿Orden entre reglas? **Recomiendo sí:** orden explícito que el admin cambia, y la opción «no seguir con otras reglas si esta actúa». Chatwoot ejecuta todas sin orden, y si dos asignan gana la última sin que nadie lo sepa.

> PREGUNTA P6: ¿Cómo se prueba una regla? **Recomiendo:** un botón Probar que evalúa las condiciones contra las últimas 100 conversaciones de la empresa y muestra en cuántas se cumpliría y qué haría en las primeras 20, sin cambiar nada. Además, las reglas nuevas se guardan inactivas por defecto.

> PREGUNTA P7: ¿Qué registro mostramos? **Recomiendo:** una línea en la conversación con la regla y lo que hizo (visible para todos), y un historial por regla de 30 días para los admins con el resultado de cada evaluación y el motivo de lo que se saltó. Es la queja más repetida de Chatwoot: «no sé por qué pasó esto».

> PREGUNTA P8: ¿Bienvenida, horario y fuera de horario van como reglas o como opciones de la bandeja? **Recomiendo:** como opciones de la bandeja (como Chatwoot), porque es lo primero que configura cualquiera y no debería necesitar entender reglas; y «dentro / fuera de horario» también como condición de las reglas. El horario lo reutiliza después el SLA.

## 16. Notas de implementación

Diferencias con lo escrito arriba, decididas al implementar (2026-12-19):

- **Origen y profundidad viajan con el job**, no en una columna `automation_depth` de los eventos: el job `automations.evaluate` lleva `origin_rule` y `depth`, y el módulo de conversaciones los toma del contexto de la regla que actúa. Así no se toca cada tabla que emite eventos.
- **El horario y las respuestas viven en el módulo `automations`** (tabla `inbox_auto_replies`, más `auto_reply_sends` para «una vez por conversación» y «una vez por día»), no como columnas de `inboxes`. El SLA podrá leer el horario de ahí.
- **Nombre de la regla en las líneas**: `conversation_events.actor_label` y `messages.sender_label` guardan el nombre de la regla cuando actuó, para que la línea se lea aunque la regla cambie de nombre o se borre. Las respuestas automáticas usan `greeting` y `out_of_office` como etiqueta y no generan línea «regla aplicada».
- **La línea dice qué regla actuó**; el detalle de cada acción (hecho, ya estaba así, no se pudo y por qué) está en el historial de la regla. Mostrar todos los eventos de la conversación sigue pendiente (spec 0024 §16).
- **Posponer** se implementó en conversaciones (`snoozed_until`, evento `snoozed`) con un trabajo periódico que despierta las conversaciones cada minuto; un mensaje del cliente también la reabre.
- **Sin trabajo cuando no hay nada que evaluar**: el evento solo encola `automations.evaluate` si la empresa tiene una regla activa de ese evento o, para mensajes, una bandeja con respuesta automática.
- **Errores**: 409 `automation_name_taken` y 422 `validation_failed` con la ruta del campo (`conditions.groups[0].conditions[1].values`, `actions[0].body` con `unknown_variable`, `unknown_reference`) en lugar de `name_taken` e `invalid_rule`.
- **Web**: el adaptador de automatizaciones llama a la API con `customFetch` y no con las funciones generadas, para no sumar a la carga inicial (ADR-0023). Los textos de las bandejas pasaron a cargarse con sus páginas (bajó la carga inicial de 250 a 244 KB).
