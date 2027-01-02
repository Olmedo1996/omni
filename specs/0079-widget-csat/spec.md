# 0079 · Encuesta de satisfacción dentro del chat web

**Estado:** Approved · **Módulo dueño:** webchat (la tarjeta y la ruta pública); csat (la respuesta) · **Depende de:** 0028, 0042 · **Fecha:** 2027-01-02

## 1. Problema
La spec 0042 manda la encuesta de satisfacción a todos los canales como un mensaje con un enlace a una página
pública. En el chat web eso obliga al visitante a salir del chat para calificar, cuando está justo ahí. Chatwoot
la muestra como una tarjeta dentro del widget. Era lo pendiente de la 0042 (§16) y uno de los puntos que Diego
pidió terminar (2027-01-02). La [investigación](../../docs/research/chatwoot-csat.md#tarjeta-en-el-widget-spec-0079)
resume lo que hace Chatwoot y sus problemas.

## 2. Objetivos / No objetivos
**Objetivos**
1. En el chat web, el mensaje de la encuesta se ve como una tarjeta con cinco caras y un comentario opcional,
   sin la línea del enlace.
2. El visitante califica ahí mismo y puede cambiar la calificación y el comentario mientras la encuesta siga
   abierta, igual que en la página pública.
3. Con la encuesta cerrada, la tarjeta lo dice y no deja responder.

**No objetivos**
- Estrellas en vez de caras, o texto del botón por bandeja.
- Cambiar cómo llega la encuesta a los demás canales: siguen con el enlace.

## 3. Actores, tenant y permisos
El visitante con su sesión del widget (0028). Solo puede calificar encuestas de su propia conversación; el
tenant, la bandeja y la conversación salen de la sesión, nunca del cuerpo del pedido.

## 4. Flujos
1. El agente resuelve la conversación del chat web y la encuesta sale (0042).
2. En el widget aparece el texto de la encuesta y debajo la tarjeta con las caras.
3. El visitante elige una cara, escribe un comentario si quiere y toca **Enviar calificación**: «¡Gracias!
   Puedes cambiarla mientras la encuesta siga abierta.».
4. Elige otra cara y toca **Cambiar calificación**: la respuesta se reemplaza y el hilo del agente suma
   «El cliente calificó N de 5».
5. Pasada la ventana, la tarjeta dice «Esta encuesta ya cerró.» y las caras quedan apagadas.

## 5. Reglas
- La tarjeta sale en el mensaje que la encuesta envió (el mensaje guarda el id de la encuesta en su
  `client_message_id` como `csat:<id>`); el resto de los mensajes no la tienen.
- Calificación entera de 1 a 5; comentario de hasta 1000 caracteres. Fuera de eso, 422.
- Una encuesta de otra conversación, o que no existe, responde 404: la misma respuesta para las dos, para no
  dar pistas.
- Encuesta cerrada: 409 `survey_closed`. El widget marca la tarjeta cerrada y conserva lo que se veía.
- El enlace sigue en el mensaje guardado (el agente y los informes lo ven igual); solo el widget quita la
  última línea cuando lleva `/survey/`.
- Las reglas por calificación (0042) actúan igual que con la página pública, porque la respuesta pasa por el
  mismo camino.

## 6. Concurrencia e idempotencia
La respuesta usa el mismo guardado que la página pública (0042 §6): una fila por encuesta, reemplazada en cada
cambio. Enviar dos veces la misma calificación deja la misma fila.

## 7. Contratos
- `GET /widget/v1/conversation`: cada mensaje puede traer `survey` con `id`, `open`, `expires_at`, `rating`
  (null antes de responder) y `comment`.
- `PUT /widget/v1/surveys/{id}` con `{"rating": 1..5, "comment": "..."}` → 200 con la encuesta como arriba;
  404 `not_found`; 409 `survey_closed`; 422 con el campo.
- Sin cambios en la API del panel ni en OpenAPI (la API del widget no está en OpenAPI, como en 0028).

## 8. Datos
Sin tablas nuevas ni migraciones.

## 9. UX
- Tarjeta bajo el texto de la encuesta: cinco caras (😞 😕 😐 🙂 😄), cada una con su nombre para lectores de
  pantalla («Calificar con 4 de 5»), un campo de comentario y un botón que dice **Enviar calificación** o
  **Cambiar calificación**. El botón queda apagado hasta elegir una cara o cambiar algo.
- Cerrada: las caras apagadas, con la elegida marcada si la hubo, y la nota «Esta encuesta ya cerró.» o
  «Gracias por tu calificación. La encuesta ya cerró.».
- Textos en español (tú) e inglés.

## 10. Observabilidad y auditoría
La respuesta deja la misma línea en el hilo (`csat_received`) y el mismo evento de reglas y webhooks que la
página pública. No se registran comentarios en los logs.

## 11. Tests
- Integración: la tarjeta en el hilo sin la línea del enlace; calificar, cambiar con comentario; 422 con 6;
  otro visitante 404; encuesta inventada 404; cerrada 409 y la tarjeta en `open=false`.
- Widget: calificar, agradecer y cambiar; una encuesta cerrada sin botón; el controlador guarda la respuesta y
  marca la cerrada.

## 12. Criterios de aceptación
- [ ] Dado un visitante del chat web con la conversación resuelta, califica dentro del chat sin abrir enlaces.
- [ ] Dado que cambia de opinión, la calificación nueva reemplaza a la anterior mientras la encuesta siga
  abierta.
- [ ] Dada una encuesta cerrada, la tarjeta lo dice y no deja responder.

## 13. Rollout
Directo. Las encuestas ya enviadas por el chat web también muestran la tarjeta.

## 14. Clarificaciones
- P: ¿Bloquear la tarjeta después de responder, como Chatwoot? → R: no: la página pública deja cambiar la
  respuesta hasta que cierra, y el widget hace lo mismo para que no haya dos reglas.
- P: ¿Calificar al tocar la cara, sin botón? → R: no: Chatwoot lo hace y el cliente no puede corregir un toque
  sin querer ni escribir antes el comentario. El botón cuesta un toque más y evita respuestas por error.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- csat expone `Module.Widget()` (encuestas por conversación y respuesta); webchat lo usa por su puerto
  `Surveys` sin importar el módulo csat.
- Para probar: [guía del chat web](../../docs/guides/webchat/README.md), Paso 8.
