# Instagram y Messenger en Chatwoot (v4.21.0)

Investigación para la spec 0051. Solo comportamiento: se leyó el código abierto de Chatwoot
(`app/models/channel/{facebook_page,instagram}.rb`, `app/controllers/webhooks/instagram_controller.rb`,
`app/jobs/webhooks/{facebook,instagram}_events_job.rb`, `app/services/{facebook,instagram}/*`,
`app/builders/messages/{instagram,messenger}/*`) y la documentación de Meta del 2026-12-26
([enviar en Messenger](https://developers.facebook.com/documentation/business-messaging/messenger-platform/send-messages),
[enviar en Instagram con Instagram Login](https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/messaging-api),
[webhooks de Instagram](https://developers.facebook.com/documentation/instagram-platform/webhooks)).
No se copia código.

## 1. Cómo se conecta

- **Messenger**: el administrador entra con Facebook (OAuth de la app de Meta de la instalación,
  `FB_APP_ID`/`FB_APP_SECRET`), elige una página y Chatwoot guarda el token de página. Al crear la
  bandeja suscribe la app a la página (`POST /{page-id}/subscribed_apps`) con los campos de
  mensajes, ecos, entregas, lecturas y reacciones.
- **Instagram**: dos caminos. «Instagram Login» (OAuth de Instagram, token de 60 días que Chatwoot
  renueva solo) o a través de la página de Facebook vinculada a la cuenta profesional. El primero
  usa `graph.instagram.com`; el segundo `graph.facebook.com`.
- Las dos rutas necesitan una **app de Meta revisada** (App Review) para hablar con cuentas que no
  son de prueba. Una instalación propia necesita su propia app.

## 2. Qué recibe

- Un solo webhook por objeto (`page` para Messenger, `instagram` para Instagram), firmado con
  `X-Hub-Signature-256` con el App Secret, y la verificación `hub.challenge`.
- Eventos: mensaje (texto y adjuntos: imagen, audio, vídeo, archivo, publicación compartida,
  historia), **eco** (lo que la empresa envió desde la app de Meta o desde Chatwoot), lectura,
  entrega, reacción y *postback* (botones).
- El remitente es un id por página (PSID) o por cuenta (IGSID). Chatwoot pide el nombre y la foto
  al Graph API al crear el contacto, y si falla crea un contacto sin nombre.
- Mensajes borrados (`is_deleted`) y menciones en historias se guardan con un texto propio.

## 3. Qué envía

- Texto y adjuntos por URL, uno por llamada.
- **Ventana de 24 h** desde el último mensaje del cliente. Pasada la ventana, solo con la etiqueta
  `HUMAN_AGENT` (7 días, solo para respuestas escritas por una persona y si la app tiene el
  permiso aprobado; en Chatwoot está detrás de un ajuste global).
- Límite de texto: 1000 bytes en Instagram; Messenger no publica un máximo y recomienda mensajes
  cortos (Chatwoot corta en 2000 caracteres).
- Error `190` (token caducado o revocado) marca la bandeja para volver a autorizar.

## 4. Problemas conocidos de Chatwoot

- **Ecos duplicados**: el eco del mensaje que envió Chatwoot puede llegar antes de que guarde el
  `message_id`; Chatwoot retrasa 2 s todo el lote con ecos para evitarlo. Es una carrera, no una
  garantía.
- **Contactos repetidos** cuando llegan dos mensajes seguidos de una persona nueva: lo arreglaron
  con un lock por remitente en Redis.
- Tokens de Instagram que caducan a los 60 días si la renovación falla en silencio.
- Un fallo al pedir el perfil deja contactos sin nombre para siempre.
- Las bandejas de Messenger e Instagram de la misma página comparten secretos de app globales: una
  instalación no puede usar dos apps de Meta.

## 5. Qué ya tiene omni

- El canal de WhatsApp (0020) resuelve la mitad del trabajo de Meta: webhook propio por conexión
  con token en la URL, verificación `hub.challenge`, firma `X-Hub-Signature-256` sobre el cuerpo
  crudo, credenciales cifradas (ADR-0040), ventana de 24 h con estado en la conversación,
  `credentials_state` con error `190`, salud periódica (0023), reacciones (0045) y adjuntos con
  descarga por job (0029).
- La ingesta (0010), la identidad de contacto por canal (0011) y la entrega con estados (0012) no
  dependen de Meta: un canal nuevo solo aporta el adaptador.
- Los duplicados de Chatwoot no aplican: los recibos y la identidad son idempotentes en
  PostgreSQL, sin locks externos.

## Lecturas por marca de tiempo (spec 0081)

Fuente: `lib/integrations/facebook/delivery_status.rb` y `lib/integrations/facebook/message_parser.rb @v4.21.0`
(solo comportamiento).

- Chatwoot lee `read.watermark` y `delivery.watermark` y encola un trabajo que marca leídos o entregados los mensajes
  de la conversación hasta esa hora.
- Para encontrar la conversación busca el contacto por el remitente y toma `Conversation.find_by(contact_id:)`: la
  primera conversación del contacto, sin mirar la bandeja ni si está abierta.

Problema que vemos: con más de una conversación, o un contacto que escribe a otra bandeja, la lectura puede ir a la
conversación equivocada y las demás nunca se marcan.

Qué hacemos: marcar por contacto **y conexión** todos los mensajes salientes hasta la marca, en cualquier conversación
de esa página, con estados que solo avanzan y un tope de 30 días hacia atrás.
