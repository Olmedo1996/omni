# 0061 · Comentarios de Instagram y Facebook

**Estado:** Approved · **Módulo dueño:** `channels` (Meta) y `conversations` · **Fecha:** 2026-12-27

## 1. Problema
Los clientes preguntan precios y disponibilidad en los comentarios de las publicaciones. Hoy omni solo recibe los mensajes directos de Messenger e Instagram (spec 0051), así que esos comentarios se pierden o se atienden desde la app de Meta. Chatwoot tampoco los recibe (ver `docs/research/social-comments-chatwoot-meta.md`). Es el punto 9 del plan 07.

## 2. Objetivos / No objetivos
Objetivos:
- Recibir los comentarios (y respuestas a comentarios) de las publicaciones de la página de Facebook y de la cuenta de Instagram conectadas.
- Responder un comentario en público, desde omni.
- Mandar una respuesta privada desde el comentario (Messenger o Instagram Direct), una vez y dentro de 7 días.
- Ocultar y volver a mostrar un comentario.
- Que el comentario de una persona quede en su conversación de siempre, marcado y con la publicación.

No objetivos (por ahora):
- Menciones en historias o publicaciones de otros, y comentarios de anuncios con su propio flujo.
- Borrar comentarios de clientes (solo ocultar).
- Reglas automáticas que respondan comentarios, y que el asistente de IA los responda en público.
- Ver la publicación completa (imagen o video): basta el enlace y su texto.

## 3. Actores, tenant y permisos
- Agentes, supervisores y administradores que pueden escribir en la conversación (mismos permisos que responder).
- Administradores activan **Recibir comentarios** en la bandeja de Messenger o Instagram (apagado por defecto).
- El tenant viene del token del webhook, como el resto de los canales; nada del cuerpo decide la empresa.

## 4. Flujos
### Principal
1. Un cliente comenta una publicación. Meta avisa al webhook de la bandeja.
2. Si la bandeja recibe comentarios, el comentario entra como mensaje del cliente en su conversación, con la marca **Comentario** y el enlace y texto de la publicación.
3. En el comentario, el agente elige:
   - **Responder en público**: escribe y envía; la respuesta aparece en la publicación y en omni como «Respuesta pública».
   - **Responder por privado**: escribe y envía; le llega un mensaje directo. En omni queda como mensaje enviado con la marca «Por privado, desde un comentario». Si la persona contesta, su respuesta entra en la misma conversación.
   - **Ocultar** / **Mostrar**: el comentario se oculta en la red social; en omni queda marcado.

### Alternativos y de fallo
- La bandeja no recibe comentarios: el evento se descarta y se cuenta, sin guardar nada.
- La respuesta privada ya se mandó, o pasaron 7 días: el botón no está; la API responde 409 `private_reply_used` o `private_reply_expired`.
- Meta rechaza la respuesta (permiso, comentario borrado): el mensaje queda fallido con su motivo, como cualquier envío.
- Un comentario editado en Facebook cambia su texto (como una edición, spec 0055); uno borrado queda como «Se borró este mensaje».
- Los comentarios que escribe la propia página (desde la app de Meta) entran como «Desde la app de Meta»; los que manda omni no se duplican.

## 5. Reglas de negocio e invariantes
- Un comentario es un mensaje entrante con `content_type = comment` y una fila en `message_comments` (publicación, enlace, texto de la publicación, comentario padre, oculto).
- Un comentario no abre la ventana de 24 h de mensajes directos: solo los mensajes directos la abren (las reglas de Meta lo exigen).
- Responder en público no depende de la ventana; responder por privado, solo de los 7 días desde el comentario.
- Una sola respuesta privada por comentario: se garantiza con una restricción única en la base.
- Al responder por privado, el `recipient_id` que devuelve Meta se agrega como identidad del contacto, si no es de otro contacto; así su respuesta llega al mismo contacto.
- El asistente de IA, las respuestas automáticas y la encuesta de satisfacción no actúan sobre comentarios.
- Texto de una respuesta: 1 a 2000 caracteres (límite de Meta para comentarios); una privada, hasta 1000.

## 6. Concurrencia e idempotencia
- El comentario se guarda con el id de Meta como `provider_message_id`: un reenvío del webhook no lo duplica.
- Responder en público y por privado aceptan `Idempotency-Key`; la respuesta pública guarda el id que devuelve Meta, y su eco no se duplica.
- Dos agentes que mandan la respuesta privada a la vez: la restricción única deja pasar uno; el otro recibe 409 `private_reply_used` y nada sale.
- Ocultar es idempotente: repetir el mismo estado no llama a Meta.

## 7. Contratos
API bajo `/api/v1`:
- `POST /conversations/{id}/messages/{message}/public-reply` (`body`) → 201 con el mensaje.
- `POST /conversations/{id}/messages/{message}/private-reply` (`body`) → 201 con el mensaje.
- `PUT /conversations/{id}/messages/{message}/hidden` (`hidden`) → 200 con el mensaje.
- El mensaje suma `comment` (publicación, enlace, texto, `hidden`, `private_reply_id`, `private_reply_until`) cuando es un comentario, y `comment_reply: public|private` cuando es una respuesta.
- Bandeja: `comments_enabled` en Messenger e Instagram.
- Errores: 409 `private_reply_used`, 409 `private_reply_expired`, 422 `not_a_comment`, 422 con campos.
- Webhooks de Meta: campo `feed` (página) y `comments` (Instagram).

## 8. Datos
- `message_comments` (tenant, message_id, post_ref, post_url, post_text, parent_ref, hidden, private_reply_message_id NULL UNIQUE, created_at). RLS.
- `inboxes.comments_enabled boolean NOT NULL DEFAULT false`.
- `messages.content_type` suma `comment`; la respuesta guarda `reply_to_id` al comentario y una marca `comment_reply`.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Comentarios | no los recibe | en la conversación de la persona | se pierden ventas |
| Respuesta privada | no | una por comentario, 7 días | regla de Meta |
| Ocultar | no | sí | spam y malos tratos |

## 9. UX
- En el hilo, un comentario se ve como el mensaje del cliente con un encabezado «Comentó en una publicación» y el enlace «Ver publicación», con el texto de la publicación recortado.
- Debajo, botones **Responder en público**, **Responder por privado** (con «Queda 1 respuesta privada, hasta el …») y **Ocultar**. Cada respuesta abre un cuadro debajo del comentario, no el compositor.
- Las respuestas enviadas muestran «Respuesta pública» o «Por privado».
- Ajustes de la bandeja: interruptor **Recibir comentarios**, con el permiso que hace falta en Meta.
- Textos en es y en, es de referencia.

## 10. Observabilidad y auditoría
- Métrica `omni.meta.comments` por canal y resultado (recibido, descartado, respondido, privado, oculto). Logs sin texto de comentarios.

## 11. Tests
- Unitarios: lectura del webhook `feed` y `comments` (alta, edición, borrado, propios).
- Integración con el Meta falso: comentario entra, respuesta pública, privada una sola vez, a los 8 días 409, ocultar; la identidad nueva hace que la respuesta del cliente llegue al mismo contacto.
- Aislamiento: rutas nuevas y la tabla nueva.
- Concurrencia: dos respuestas privadas a la vez, una sola sale.
- Web: comentario con acciones, respuesta pública, privada, ocultar.

## 12. Criterios de aceptación
- [ ] Dada una bandeja con comentarios activados, cuando un cliente comenta, el comentario aparece en su conversación con la publicación.
- [ ] Cuando el agente responde en público, la respuesta llega a la publicación y se ve en omni.
- [ ] Cuando el agente responde por privado, la persona recibe un mensaje directo y su respuesta entra en la misma conversación.
- [ ] Una segunda respuesta privada al mismo comentario se rechaza.

## 13. Rollout
Migración nueva. Apagado por defecto por bandeja. En Meta hay que suscribir los campos `feed` o `comments` y pedir los permisos de comentarios; la guía lo explica.

## 14. Clarificaciones
- P: ¿Conversación aparte por publicación o la de siempre? → R: la de siempre, marcada; todo lo del cliente en un lugar (recomendación propia aprobada según la regla de Diego de 2026-12-24).
- P: ¿El compositor responde comentarios? → R: no; responde mensajes directos. Los comentarios tienen su propio cuadro, para no publicar por error.
- P: ¿Se borran comentarios? → R: no, solo se ocultan.

## 15. Preguntas abiertas
Ninguna.

## 16. Correcciones durante la implementación
- Los comentarios que escribe la propia página no se guardan (§4): el webhook no dice a qué comentario responden, y las respuestas públicas de omni ya están en la conversación.
- `message_comments` no guarda el texto de la publicación: el webhook no lo trae. Queda el enlace (Facebook) y el id.
- El comentario no dispara ninguna regla automática (no solo las respuestas automáticas), ni el análisis de tono, ni las palabras de consentimiento, ni el asistente.
- La edición y el borrado de un comentario también se descartan cuando la bandeja no recibe comentarios, antes de crear el contacto.
- Un webhook repetido se reconoce por el id del comentario: uno que llegó con la opción apagada no se vuelve a tomar al encenderla.
- La métrica `omni.meta.comments` cuenta lo que hacen las personas (`reply_public`, `reply_private`, `hidden`, `shown`); lo recibido y lo descartado está en los eventos del webhook (`kind=comment`) y en el resultado `comments_off` de los recibos.
- La clave de idempotencia de las respuestas es `client_message_id` en el cuerpo, como al enviar mensajes.
- Error nuevo: 409 `comment_rejected` cuando Meta no acepta ocultar o mostrar.
