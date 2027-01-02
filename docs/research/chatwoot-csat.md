# Chatwoot: encuestas de satisfacción (CSAT) · v4.21.0

Comportamiento observado en el código abierto (sin `enterprise/`). Solo comportamiento y diseño; nada de código.

## Qué hace

- **Por bandeja**: `inboxes.csat_survey_enabled` y `csat_config` (jsonb): mensaje, tipo de visualización (emoji o estrellas), texto del botón, idioma, reglas por etiquetas (`contains` / `does_not_contain`) y `response_window_days` (por defecto 14; validado entero positivo). `app/models/concerns/inbox_csat.rb @v4.21.0`.
- **Cuándo se envía** (`app/services/csat_survey_service.rb @v4.21.0`): al resolver la conversación, si la bandeja lo tiene activo, si las reglas de etiquetas lo permiten y **si nunca se envió una encuesta en esa conversación** (busca un mensaje `input_csat`). Una conversación reabierta y resuelta otra vez no recibe otra.
- **Cómo llega**: en el widget es un mensaje `input_csat` que se califica ahí mismo. En los demás canales el texto lleva un enlace a `FRONTEND_URL/survey/responses/<uuid de la conversación>` (`app/presenters/message_content_presenter.rb @v4.21.0`). En WhatsApp Cloud y Twilio usa una plantilla aprobada con un botón de URL; sin plantilla y con la ventana de 24 h cerrada no envía y deja una actividad «no se envió por la ventana».
- **Respuesta** (`app/builders/csat_surveys/response_builder.rb`, `app/controllers/public/api/v1/csat_survey_controller.rb @v4.21.0`): calificación 1 a 5 y comentario; se guarda en `csat_survey_responses` con el agente asignado en ese momento, el contacto y la conversación. Puede cambiarse mientras dure la ventana; después responde «expirada».
- **Reportes** (`app/controllers/api/v1/accounts/csat_survey_responses_controller.rb @v4.21.0`): lista paginada con filtros (rango, agentes, bandeja, equipo, calificación), métricas (total de respuestas, distribución, puntaje de satisfacción = respuestas 4 y 5 / total, tasa de respuesta = respuestas / encuestas enviadas) y descarga CSV. Las «notas de revisión» son de pago.

## Problemas que vemos

1. El enlace público usa el UUID de la conversación: quien lo tenga califica, y es el mismo identificador de la conversación en otras URL públicas.
2. Una sola encuesta por conversación para siempre: los clientes que vuelven por la misma conversación nunca califican la segunda atención.
3. Se envía aunque nadie del equipo haya respondido (conversaciones cerradas sin atender, spam), lo que ensucia la tasa de respuesta.
4. Sin encuesta en canales con ventana cerrada y sin plantilla, y solo una actividad lo dice.
5. Las métricas mezclan respuestas del rango por su fecha de respuesta con encuestas por su fecha de envío.
6. No hay evento para reaccionar a una mala calificación (asignar a un supervisor, etiquetar).

## Qué tomamos

Encuesta por bandeja al resolver, reglas por etiquetas, ventana para responder y cambiar la respuesta, calificación en el widget y enlace en los demás canales, reporte con puntaje, tasa, distribución, filtros y CSV.

## Tarjeta en el widget (spec 0079)

Fuente: `app/javascript/shared/components/CustomerSatisfaction.vue` y
`app/controllers/api/v1/widget/messages_controller.rb @v4.21.0` (solo comportamiento).

- El mensaje `input_csat` se dibuja como una tarjeta con caras (o estrellas, según la bandeja) y un campo de
  comentario.
- Tocar una cara **envía la calificación en el acto**; el comentario se manda aparte con su botón.
- Una vez que hay comentario, la tarjeta queda bloqueada. La ventana vencida responde 422
  `csat_survey_expired` y la tarjeta dice que expiró.

Problemas que vemos:
1. Un toque sin querer queda como calificación, y la tarjeta se bloquea aunque la página pública deja
   cambiar la respuesta hasta que vence: dos reglas distintas para la misma encuesta.
2. El vencimiento responde 422, como un dato inválido, y no un conflicto.

Qué tomamos: la tarjeta dentro del chat con caras y comentario. Mejoramos: se envía con un botón, se puede
cambiar hasta que la encuesta cierra (igual que la página pública) y el cierre responde 409 `survey_closed`.
