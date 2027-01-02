# 0042 · Encuestas de satisfacción (CSAT)

**Estado:** Approved · **Módulo dueño:** `csat` (nuevo) · **Fecha:** 2026-12-24

## 1. Problema
Omni no sabe si los clientes quedaron conformes. Chatwoot manda una encuesta al resolver, pero solo una vez por conversación, aunque nadie haya respondido, y con un enlace que usa el identificador de la conversación ([investigación](../../docs/research/chatwoot-csat.md)).

## 2. Objetivos / No objetivos
### Objetivos
- Encuesta configurable por bandeja que se envía al resolver una conversación atendida.
- Calificación de 1 a 5 y comentario opcional: en el widget dentro del chat; en WhatsApp, Telegram, email y el simulador con un enlace a una página pública.
- Ver la calificación en la conversación y un reporte **Satisfacción** con puntaje, tasa de respuesta, distribución, lista filtrable y CSV; cada agente ve la suya en **Mis métricas**.
- Un evento `csat_received` para las reglas de automatización (por ejemplo, etiquetar o asignar a un supervisor una mala calificación).
### No objetivos
- Plantillas de WhatsApp para enviar la encuesta con la ventana cerrada (otra spec).
- Calificar respondiendo un número en el chat.
- Encuestas con varias preguntas, NPS o notas de revisión.

## 3. Actores, tenant y permisos
- **Administrador**: configura la encuesta de cada bandeja (`inboxes.manage`).
- **Supervisor y administrador**: ven el reporte de la empresa (`reports.view`, como la spec 0033).
- **Agente**: ve la calificación en las conversaciones que puede ver y la suya en Mis métricas.
- **Cliente**: califica desde el widget o la página pública con el token de su encuesta; no necesita sesión. El token identifica la encuesta y su empresa; ninguna otra entrada elige el tenant.

## 4. Flujos
### Principal
1. Un agente (o una regla, o el cierre por lote) resuelve una conversación de una bandeja con la encuesta activa.
2. En la misma transacción se encola `csat.send` (InsertTx). El job decide si corresponde (§5), crea la encuesta con su token y envía el mensaje como respuesta automática de la bandeja (tipo `csat`), fuera de la transacción de la resolución.
3. Widget: el mensaje se muestra como una tarjeta con cinco caras y un campo de comentario. Otros canales: el texto configurado y el enlace `APP_PUBLIC_URL/survey/<token>`.
4. El cliente elige una calificación (y comenta si quiere). Se guarda la respuesta; la conversación muestra «El cliente calificó 4 de 5» con el comentario; se emite `csat_received`.
5. Mientras dure la ventana, el cliente puede cambiar la calificación o el comentario; la conversación muestra el último valor.
### Alternativos y de fallo
- Canal con ventana de respuesta cerrada (WhatsApp sin mensaje del cliente en 24 h): no se envía; la conversación registra «No se envió la encuesta: la ventana de respuesta está cerrada».
- El envío falla en el proveedor: el mensaje queda fallido como cualquier otro; la encuesta existe pero no cuenta como enviada para la tasa.
- Enlace vencido o token desconocido: la página dice «Esta encuesta ya no recibe respuestas» sin decir de qué empresa es.
- La conversación se reabre antes de que el cliente responda: la encuesta sigue abierta hasta su vencimiento.

## 5. Reglas de negocio e invariantes
1. Se envía si: la bandeja tiene la encuesta activa; en el ciclo que se cierra alguien del equipo respondió al cliente (un mensaje saliente de una persona); las reglas de etiquetas lo permiten (`incluye alguna` / `no incluye ninguna`); y no se envió otra encuesta en esa conversación en las últimas 24 horas.
2. Una encuesta por ciclo de resolución: un segundo `resolved` del mismo ciclo (doble clic, reintento del job) no crea otra.
3. La respuesta pertenece al ciclo: guarda bandeja, equipo y agente asignado en el momento de resolver, para que el reporte no cambie si después se reasigna.
4. Calificación entera 1 a 5; comentario hasta 1 000 caracteres, sin HTML. Satisfecho = 4 o 5.
5. Ventana para responder: 1 a 90 días, por defecto 7. Después la encuesta no acepta cambios.
6. El token es aleatorio (32 bytes) y se guarda solo su hash; una encuesta, un token.
7. El texto de la encuesta es configurable por bandeja (hasta 500 caracteres) con un texto por defecto en el idioma de la empresa.

## 6. Concurrencia e idempotencia
- `csat_surveys` tiene una clave única por (tenant, conversación, ciclo): el job repetido o dos resoluciones a la vez dejan una encuesta y un mensaje (`ON CONFLICT DO NOTHING` y envío solo si la fila es nueva).
- La respuesta se guarda con `INSERT … ON CONFLICT (survey_id) DO UPDATE` y solo si la encuesta no venció (`expires_at > now()` en la misma sentencia).
- El evento `csat_received` se encola en la transacción de la respuesta.

## 7. Contratos
- `GET/PUT /api/v1/inboxes/{id}/csat`: configuración (activa, mensaje, ventana, reglas de etiquetas). 422 con campos.
- `GET /api/v1/reports/csat`: métricas del rango y filtros (bandejas, equipos, agentes, calificaciones). `GET /api/v1/reports/csat/responses`: lista paginada por cursor. `GET /api/v1/reports/csat/responses.csv`.
- `GET /api/v1/conversations/{id}/csat`: las calificaciones de la conversación.
- Públicas, sin sesión y con límite por IP: `GET /api/public/v1/surveys/{token}` (nombre de la empresa, texto, estado, respuesta actual) y `PUT /api/public/v1/surveys/{token}` (`rating`, `comment`). 404 para token desconocido; 410 `survey_closed` vencida.
- Widget: `PUT /api/widget/v1/surveys/{id}` con la sesión del visitante, solo para encuestas de sus conversaciones.
- Evento de automatización `csat_received` con condición `csat_rating` (igual, menor o igual, mayor o igual).
- Realtime: `conversation.csat` a quienes ven la conversación.

## 8. Datos
- `inbox_csat_settings` (tenant, inbox PK, enabled, message, window_days, label_rule, label_ids, version).
- `csat_surveys` (id, tenant, conversation, cycle, inbox, team, assignee, message_id, token_hash único, sent_at, expires_at) con RLS.
- `csat_responses` (survey PK, tenant, rating, comment, created_at, updated_at) con RLS e índices por (tenant, created_at), (tenant, assignee) e inbox.
- Retención: las respuestas se borran con la conversación; las encuestas sin respuesta se purgan a los 180 días.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.21.0) | omni | Por qué cambia |
|---|---|---|---|
| Cuándo | Al resolver, una vez por conversación | Una por ciclo, solo si alguien respondió, máximo una cada 24 h | Califica cada atención y no encuesta lo que nadie atendió |
| Enlace | UUID de la conversación | Token aleatorio por encuesta, guardado como hash | Nadie califica con un identificador que circula en otras URL |
| Ventana | 14 días | 7 por defecto, 1 a 90 | Opinión cercana a la atención |
| Agente | Asignado al responder | Asignado al resolver | El reporte no cambia si después se reasigna |
| Tasa | Respuestas del rango / encuestas del rango | Por encuestas enviadas en el rango y sus respuestas | Numerador y denominador del mismo grupo |
| Mala calificación | Sin evento | `csat_received` en las reglas | Reaccionar sin mirar el reporte |

## 9. UX
- **Ajustes → Bandejas → (bandeja) → Encuesta**: activar, texto con vista previa, ventana en días, reglas por etiquetas.
- **Conversación**: evento en la línea de tiempo con las caras y el comentario; chip de calificación en el panel de contacto.
- **Reportes → Satisfacción**: tres cifras (puntaje, respuestas, tasa), barras de distribución 1 a 5, lista con contacto, agente, calificación, comentario y enlace a la conversación; filtros de rango, bandeja, equipo, agente y calificación; CSV. **Mis métricas** suma el puntaje propio.
- **Página pública** `/survey/<token>`: liviana, sin sesión, con el nombre de la empresa, las cinco caras accesibles por teclado (radio group con etiquetas «Muy mal» a «Excelente»), comentario y «Enviar»; tras enviar, «¡Gracias!» con la opción de cambiar la respuesta.
- **Widget**: la misma tarjeta dentro del chat.

## 10. Observabilidad y auditoría
Métricas `omni.csat.sent`, `omni.csat.skipped{reason}`, `omni.csat.responses`. Logs sin comentario ni token. Cambios de configuración en el audit de la bandeja.

## 11. Tests
- Unitarios: reglas de envío, etiquetas, ventana, puntaje y tasa.
- Integración: resolver → encuesta → enlace → calificar → cambiar → vencer; widget; ventana cerrada; job repetido; dos resoluciones a la vez.
- Aislamiento: las operaciones nuevas, el job y las tablas; un token de otra empresa no expone nada.
- Web: ajustes de la bandeja, reporte, página pública; E2E con el simulador y el widget.

## 12. Criterios de aceptación
- [ ] Dado una bandeja con encuesta y una conversación respondida, cuando se resuelve, entonces el cliente recibe la encuesta una sola vez aunque se resuelva dos veces seguidas.
- [ ] Dado una conversación sin respuesta del equipo, cuando se resuelve, entonces no hay encuesta.
- [ ] Dado el enlace de la encuesta, cuando el cliente elige 2 y comenta, entonces la conversación y el reporte lo muestran, con el agente que la resolvió.
- [ ] Dado una encuesta vencida, cuando se intenta calificar, entonces responde 410 y no cambia nada.
- [ ] Dado una regla con `csat_received` y calificación ≤ 2, cuando el cliente califica 1, entonces la regla actúa.

## 13. Rollout
Sin flag: cada bandeja empieza con la encuesta apagada. Un PR con backend, página pública, widget, reporte y E2E.

## 14. Clarificaciones
- 2026-12-24 · Diego pidió que la sesión revise y apruebe sus propias recomendaciones («Continúa automáticamente»). Decisiones tomadas:
  - P: ¿Una encuesta por conversación o por ciclo? → R: por ciclo, con un mínimo de 24 h entre encuestas de la misma conversación.
  - P: ¿Encuestar conversaciones que nadie respondió? → R: no.
  - P: ¿Ventana por defecto? → R: 7 días, configurable de 1 a 90.
  - P: ¿A quién se atribuye? → R: al asignado, equipo y bandeja al resolver.
  - P: ¿Escala? → R: 1 a 5 con caras, como Chatwoot; sin estrellas para no duplicar la configuración.
  - P: ¿Plantilla de WhatsApp para la ventana cerrada? → R: fuera de esta spec; se registra que no se envió.
  - P: ¿Calificar respondiendo un número? → R: no: reabriría la conversación y confunde mensajes reales.
  - P: ¿Evento para reglas? → R: sí, `csat_received` con condición de calificación.

## 15. Preguntas abiertas
Ninguna.

## 16. Decisiones de implementación
- 2026-12-24 · La tarjeta para calificar dentro del chat web queda para después: todos los canales, chat web incluido, reciben el mismo mensaje con el enlace a la página pública. Así hay un solo camino que probar y el widget no crece.
- 2027-01-02 · La tarjeta dentro del chat web llegó con la [spec 0079](../0079-widget-csat/spec.md): el mensaje guardado sigue con el enlace y el widget lo muestra como tarjeta.
- 2026-12-24 · El mensaje de la encuesta sale como mensaje automático con remitente «csat» (la interfaz lo muestra como «Encuesta») y puede enviarse a una conversación ya resuelta; solo la encuesta tiene ese permiso.
- 2026-12-24 · El token del enlace lleva la empresa (16 bytes) y 32 bytes al azar, en base64url (64 caracteres); en la base solo se guarda su SHA-256.
- 2026-12-24 · Las líneas del hilo (`csat_sent`, `csat_not_sent`, `csat_received`) son eventos de la conversación; para `csat_received` el motivo guarda la calificación («1» a «5»), sin el comentario.
- 2026-12-24 · El CSV de respuestas se arma en el navegador siguiendo el cursor (hasta 10 000 líneas), como el resto de informes.
- 2026-12-24 · Las encuestas sin respuesta se borran a los 180 días (trabajo diario `csat.purge`); las respondidas se conservan para los informes.
