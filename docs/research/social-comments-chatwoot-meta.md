# Comentarios de Instagram y Facebook: Chatwoot y la API de Meta

Fecha: 2026-12-27 · Para la spec 0061 (punto 9 del plan 07).

## Chatwoot v4.21.0

- No recibe comentarios. Sus canales Facebook e Instagram solo suscriben y procesan mensajes directos (`messages`, `messaging_postbacks`, `message_echoes`, `message_reactions`); no hay manejo de los campos `feed` ni `comments` en el código abierto (búsqueda sin resultados fuera de `enterprise/`, que no se lee).
- Quien quiere atender comentarios en Chatwoot usa otra herramienta. Es un hueco conocido, no un comportamiento a copiar.

## Lo que permite Meta

Facebook (página):
- Webhook del objeto `page`, campo `feed`: `entry[].changes[].value` con `item: comment`, `verb` (`add`, `edited`, `remove`), `comment_id`, `post_id`, `parent_id`, `from {id, name}`, `message`, `created_time` y `post.permalink_url`.
- Responder en público: `POST /{comment-id}/comments` con `message`. Ocultar: `POST /{comment-id}` con `is_hidden`.
- Respuesta privada: `POST /{page-id}/messages` con `recipient: {comment_id}`; una por comentario y dentro de los 7 días. La respuesta trae `recipient_id`, el id de la persona en Messenger.

Instagram (cuenta profesional):
- Webhook del objeto `instagram`, campo `comments`: id del comentario, texto, `from {id, username}`, `media {id}` y `parent_id`. No avisa de ediciones.
- Responder en público: `POST /{ig-comment-id}/replies` con `message`; devuelve el id del comentario nuevo. Ocultar: `POST /{ig-comment-id}?hide=true|false`.
- Respuesta privada: `POST /{ig-id}/messages` con `recipient: {comment_id}`; un solo mensaje por comentario, dentro de los 7 días; si la persona contesta, se sigue dentro de las 24 h. La respuesta trae `recipient_id` (su id de Instagram para mensajes) y `message_id`.
- Permisos: `instagram_manage_comments` (o `instagram_business_manage_comments`), y en Facebook `pages_manage_engagement` y `pages_read_user_content`.

Fuentes: documentación de Meta sobre [respuestas privadas de Instagram](https://developers.facebook.com/docs/instagram-platform/private-replies/), [moderación de comentarios](https://developers.facebook.com/documentation/instagram-platform/comment-moderation), [el comentario de IG](https://developers.facebook.com/docs/instagram-platform/instagram-graph-api/reference/ig-comment) y [respuestas privadas de Messenger](https://developers.facebook.com/docs/messenger-platform/instagram/features/private-replies/).

## Qué toma omni

- Los comentarios entran en la conversación de siempre de la persona, marcados como comentario y con la publicación, para que el equipo vea todo lo de un cliente en un solo lugar.
- Cada comentario tiene sus propias acciones: responder en público, por privado (una vez) y ocultar.
- La respuesta privada une el id de mensajes de la persona a su contacto, para que su respuesta caiga en la misma conversación.
