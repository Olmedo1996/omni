# 0051 · Canales de Messenger e Instagram

**Estado:** Approved · **Módulo dueño:** channels (adaptadores `messenger` e `instagram`; cambios en integrations, conversations y bootstrap) · **Depende de:** 0010, 0011, 0012, 0017, 0020, 0023, 0029, 0045 · **Fecha:** 2026-12-26

> Referencias: [chatwoot-instagram-messenger](../../docs/research/chatwoot-instagram-messenger.md) (cómo lo resuelve Chatwoot v4.21.0), [0020 WhatsApp](../0020-whatsapp-cloud-api/spec.md), [ADR-0007](../../docs/adr/0007-channel-providers.md), [ADR-0040](../../docs/adr/0040-encrypted-provider-credentials.md). Documentación de Meta consultada el 2026-12-26: [enviar en Messenger](https://developers.facebook.com/documentation/business-messaging/messenger-platform/send-messages), [enviar en Instagram con Instagram Login](https://developers.facebook.com/documentation/instagram-platform/instagram-api-with-instagram-login/messaging-api), [webhooks de Instagram](https://developers.facebook.com/documentation/instagram-platform/webhooks). Solo comportamiento; no se copia código de Chatwoot.

## 1. Problema
Muchos equipos atienden también por los mensajes directos de su página de Facebook y de su cuenta profesional de Instagram. Hoy omni no los recibe, así que esas conversaciones quedan fuera de la bandeja, de las reglas, del SLA y de los informes. WhatsApp (0020) ya resolvió el webhook firmado de Meta, la ventana de 24 h y las credenciales cifradas; estos dos canales reutilizan esas piezas.

## 2. Objetivos / No objetivos
**Objetivos**
1. Proveedores `messenger` e `instagram` en integrations: un administrador crea la bandeja pegando los datos de su app de Meta; omni los verifica con Meta y suscribe la app a la página o a la cuenta antes de guardar.
2. Webhook propio de cada conexión, con la verificación `hub.challenge` y la firma `X-Hub-Signature-256` sobre el cuerpo crudo, igual que WhatsApp.
3. Entrantes: texto, adjuntos (imagen, audio, vídeo, archivo) con descarga por la 0029, respuestas a botones como texto, y con texto propio las publicaciones compartidas, las respuestas y menciones en historias, los stickers y los mensajes borrados.
4. Salientes: texto y adjuntos dentro de la ventana de 24 h. Fuera de ella, la etiqueta `HUMAN_AGENT` (7 días) solo si el administrador la activa en la bandeja.
5. Estados: entregado y leído (Messenger), leído (Instagram), monótonos (0012).
6. **Ecos**: lo que la empresa responde desde la app de Facebook, Messenger o Instagram aparece en la conversación como mensaje saliente «enviado desde la app de Meta», sin duplicar lo que envió omni.
7. Reacciones entrantes en los dos canales y salientes en Instagram (0045).
8. Nombre y foto del cliente desde el perfil de Meta, pedidos por job y reintentados.
9. Salud (0023): token rechazado (`190`) marca credenciales inválidas; el token de Instagram se renueva solo antes de caducar.

**No objetivos** (specs propias)
- Alta con un clic (OAuth con Facebook o Instagram Login desde omni): necesita una app de Meta de la instalación con *App Review*. Ver §14.
- Instagram a través de la página de Facebook vinculada (Graph `graph.facebook.com` con el token de página): una sola ruta, Instagram Login. Ver §14.
- Comentarios de publicaciones y respuestas privadas, menús persistentes, plantillas genéricas, respuestas rápidas salientes.
- Indicador «escribiendo» y marcar como leído hacia Meta.
- Varias páginas o cuentas con una misma URL de webhook (una app de Meta compartida). Ver §14.
- Anuncios *Click-to-Messenger* y su ventana de 7 días.

## 3. Actores, tenant y permisos
- **Administrador** (`inboxes.manage`): crea la bandeja, ve la URL del webhook y el token de verificación, activa la etiqueta de agente humano, pega un token nuevo.
- **Miembro del inbox** (`conversations.write`): contesta y ve la ventana.
- **Meta**: llama al webhook. El tenant sale **solo** de la conexión que resuelve el token de la URL. Un evento de otra página o cuenta se descarta (§5.1).

## 4. Flujos
### Principal (Messenger)
1. Ajustes → Bandejas → Nueva → Messenger: el administrador pega el **ID de la página**, el **token de acceso de la página** y el **App Secret**.
2. Fuera de la transacción, omni pide `GET /{page-id}?fields=id,name` (el token es de esa página) y `POST /{page-id}/subscribed_apps` con `messages, message_echoes, message_deliveries, message_reads, message_reactions, messaging_postbacks`. Si las dos responden bien, guarda la conexión con las credenciales cifradas y el nombre de la página en `config`.
3. La pestaña Conexión muestra la URL `https://<PUBLIC_BASE_URL>/webhooks/messenger/<token>` y el token de verificación, con los pasos para pegarlos en la app de Meta (producto Messenger, objeto `page`).
4. El cliente escribe: recibo por evento (0010), identidad por PSID (0011), conversación y mensaje en tiempo real. Un job pide el perfil (`first_name`, `last_name`, `profile_pic`) y completa el contacto.
5. El agente contesta: `POST /{page-id}/messages` con `messaging_type=RESPONSE` y el `message_id` devuelto como `provider_message_id`.

### Principal (Instagram)
Igual, con el **ID de la cuenta de Instagram**, el **token de acceso de Instagram** (de larga duración) y el **App Secret de Instagram**. Verificación: `GET graph.instagram.com/me?fields=user_id,username,name` debe devolver ese `user_id`; suscripción: `POST /me/subscribed_apps` con `messages, message_reactions, messaging_seen, messaging_postbacks`. Envío: `POST graph.instagram.com/{ig-id}/messages`. Perfil: `name, username, profile_pic`.

### Alternativos y de fallo
- Token o App Secret mal pegados → `422 credentials_rejected`. El token es de otra página o cuenta → `422 external_id_mismatch`. La suscripción falla por permisos → `422 credentials_missing_permission`. Meta caído → `503 provider_unavailable`.
- Firma inválida → `401`; cuerpo de otro objeto (`page` en la URL de Instagram) → `400`.
- Texto con la ventana cerrada y sin la etiqueta activada → `422 reply_window_closed` antes de guardar. Con la etiqueta activada y una respuesta de una persona: se envía con `messaging_type=MESSAGE_TAG` y `tag=HUMAN_AGENT` hasta 7 días; después, `422 reply_window_closed`. Una regla, una macro automática o el asistente de IA nunca usan la etiqueta.
- Meta responde que la ventana está cerrada (código `10` subcódigo `2018278`, o `551`) aunque omni la creía abierta: fallo permanente con ese código.
- `190`: fallo permanente y `credentials_state = invalid` (como WhatsApp); `PUT …/credentials` lo corrige sin cambiar la URL.
- Límites de Meta (`4`, `613`, `80006`) o 5xx/red antes de enviar: reintento con espera. Tiempo agotado tras enviar: `unknown`, sin reintento automático (0012).
- El perfil no se puede leer (privacidad, `190`, 5xx): tres reintentos con espera; el contacto queda como «Cliente de Messenger» o «Cliente de Instagram» con el id visible en el detalle.
- Token de Instagram que caduca: el job diario lo renueva (`GET graph.instagram.com/refresh_access_token?grant_type=ig_refresh_token`) cuando pasaron 7 días desde la última renovación; si Meta lo rechaza, credenciales inválidas y aviso de salud (0023).

## 5. Reglas de dominio
### 5.1 Conexión y webhook
- `external_id`: el ID de la página o de la cuenta de Instagram, único entre conexiones activas de toda la plataforma.
- Una conexión = una app de Meta = una página o cuenta (§14). Cada `entry.id` que no es el de la conexión se descarta y se cuenta (`omni.meta.webhook.events{kind="foreign"}`).
- El App Secret es obligatorio; sin él no se crea la bandeja ni se acepta un `POST`.
- Se recorren todas las `entry` y todos los `messaging` del lote, un recibo por evento.
- Versión de la Graph API: `META_GRAPH_API_VERSION` (por defecto `v24.0`, la misma que WhatsApp). `META_GRAPH_BASE_URL` e `INSTAGRAM_GRAPH_BASE_URL` apuntan al Meta falso solo fuera de producción.
- `MESSENGER_ENABLED` e `INSTAGRAM_ENABLED` registran cada proveedor (por defecto `false`, como WhatsApp).

### 5.2 Ventana
- La misma regla que WhatsApp: `contact_identities.last_inbound_at` con la hora de Meta, `GREATEST`, abierta 24 h. Ningún cambio en el núcleo: la capacidad `ReplyWindow` del proveedor la decide.
- Nueva capacidad `HumanAgentWindow` (7 días): solo cuenta si la bandeja tiene `config.human_agent_tag = true` y quien envía es una persona. La API devuelve `reply_window.human_agent_closes_at` para que el composer diga «Ventana de agente humano hasta …».

### 5.3 Entrantes
- `EventID`: el `mid` para mensajes; `mid:read`, `mid:delivery`, `mid:reaction:<acción>:<emoji>` para los demás. Las lecturas de Messenger traen un `watermark` en vez de `mid`: marcan leídos todos los salientes hasta esa hora (`EventID` `read:<watermark>`).
- `ContactRef`: el PSID o el IGSID.
- Tipos: `image`, `audio`, `video`, `file` → adjunto descargado por la 0029 (la URL de Meta caduca: se descarga enseguida); `share` → «Publicación compartida» con el enlace; `story_mention` → «Te mencionó en una historia»; respuesta a una historia → el texto y «Respondió a tu historia»; sticker o `like_heart` → «Sticker»; `is_deleted` → el mensaje guardado pasa a «Mensaje borrado» y su texto se borra (§14); `postback` y `quick_reply` → su texto; lo demás → «Mensaje no compatible».
- `is_unsupported` seguido del mensaje real con el mismo `mid`: lo reemplaza, como en WhatsApp.

### 5.4 Ecos
- Un eco (`is_echo = true`) con un `mid` que omni ya tiene como `provider_message_id` no cambia nada.
- Un eco con un `mid` desconocido puede ser un envío de omni cuyo job aún no guardó el `mid`: el job de proceso se reprograma hasta 2 minutos. Pasado ese tiempo, se guarda como mensaje saliente `sender_type = 'channel'` («Enviado desde la app de Meta»), con estado `sent`, sin autor de omni y sin pasar por la entrega.
- Un eco que trae `app_id` de la propia app de la conexión y `metadata` con el id del mensaje de omni (omni envía `metadata = "omni:<message_id>"`) se resuelve sin esperar: es nuestro.
- Un eco no reabre la ventana ni cuenta como respuesta del equipo para el SLA (0034) ni para los informes de primera respuesta.

### 5.5 Salientes
- Texto: hasta 2000 caracteres en Messenger y 1000 bytes UTF-8 en Instagram (`MaxTextLength` y una comprobación de bytes para Instagram), antes de guardar.
- Adjuntos (0029): uno por llamada con la URL firmada de omni; tamaños de la capacidad `FileFits`: imagen 8 MB, audio, vídeo y archivo 25 MB (Instagram solo PDF como archivo).
- Texto y adjuntos en el mismo mensaje: primero los adjuntos, después el texto; el mensaje toma el `mid` del último envío y un fallo de cualquiera lo deja `failed` con el código.
- Reacciones salientes en Instagram con `sender_action = react|unreact`; en Messenger la capacidad `Reactions` queda en `false` hasta que Meta las ofrezca en la Send API.

## 6. Concurrencia e idempotencia
| Qué puede pasar | Mecanismo |
|---|---|
| Meta reentrega un webhook | Recibo único por `(conexión, provider_event_id)` (0010) |
| Dos mensajes seguidos de un cliente nuevo | Identidad única por `(conexión, contact_ref)` e índice de conversación activa (0011): un contacto y una conversación, sin locks externos |
| Eco antes de que el job guarde el `mid` | `metadata` con el id de omni; si falta, `JobSnooze` hasta 2 min y `ON CONFLICT` sobre `provider_message_id` |
| Lecturas y entregas desordenadas | Estados por rango (0012) |
| Dos renovaciones del token de Instagram | `UPDATE … WHERE credentials_version = $leída` (0020) |
| Perfil pedido dos veces | El job lleva `UniqueOpts` por identidad; escribir el nombre solo si el contacto aún tiene el nombre por defecto |

Ninguna llamada a Meta ocurre dentro de una transacción.

## 7. API
| Operación | Detalle |
|---|---|
| `GET/POST /webhooks/messenger/{token}`, `GET/POST /webhooks/instagram/{token}` | Como los de WhatsApp. |
| `POST /api/v1/inboxes` con `provider: "messenger" \| "instagram"` | Campos de §4; errores de §4. |
| `PUT /api/v1/inboxes/{id}/credentials` | El de la 0020, sin cambios. |
| `PATCH /api/v1/inboxes/{id}` | + `channel_settings.human_agent_tag` (boolean, solo `inboxes.manage`, solo estos proveedores; `422 capability_unsupported` en otros). |
| `Conversation.reply_window` | + `human_agent_closes_at` (nullable). |
| `Message` | `sender_type` + `channel`; `content_type` + `share`, `story_mention`, `story_reply`, `deleted`. |
| `Provider.capabilities` | + `human_agent_window_hours`. |

## 8. Datos
- Sin tablas nuevas. `messages.sender_type` admite `channel`; `messages.content_type` admite `share`, `story_mention`, `story_reply` y `deleted`.
- `channel_connections.config`: `page_name` o `username`, `human_agent_tag`, `token_refreshed_at` (Instagram).

| Concepto | Chatwoot | omni | Por qué cambia |
|---|---|---|---|
| Eco antes del `message_id` | Retrasa 2 s todo el lote | `metadata` propio y reprogramación hasta 2 min | Un retraso fijo es una carrera |
| Contacto repetido con dos mensajes seguidos | Lock por remitente en Redis | Identidad única en PostgreSQL | Sin estado externo que caduque |
| Perfil que no se pudo leer | Contacto sin nombre para siempre | Job con reintentos y nombre por defecto | El agente sabe de qué canal es |
| Token de Instagram | Renovación al leerlo; si falla, en silencio | Job diario y salud de la 0023 | El administrador se entera |
| Varias apps de Meta | Secretos globales de la instalación | App Secret por bandeja | Cada empresa usa su app |
| Etiqueta de agente humano | Ajuste global | Por bandeja y solo para personas | Respeta la política de Meta |

## 9. UX
- **Nueva bandeja**: Messenger e Instagram, con los 3 campos, ayuda de dónde sacar cada uno y enlace a la guía; al guardar, la pestaña Conexión.
- **Conexión**: URL del webhook, token de verificación, nombre de la página o `@usuario`, estado de las credenciales, «Cambiar token» y el interruptor «Responder hasta 7 días (agente humano)» con la nota de que la app necesita el permiso de Meta.
- **Conversación**: el icono del canal en la lista y el encabezado; la ventana como en WhatsApp; los ecos con la etiqueta «Desde la app de Meta»; las menciones y respuestas a historias con su texto propio.
- Copy en español con tú, sin texto literal en `.tsx`.

## 10. Observabilidad
- `omni.meta.webhook.events{provider, kind}` (message, echo, read, delivery, reaction, postback, foreign, ignored).
- `omni.meta.echo.waits{result}` (own, external, timeout).
- `omni.meta.profile.fetch{provider, result}` y `omni.meta.token.refresh{result}`.
- Logs sin contenido de mensajes ni tokens.

## 11. Tests
- Unitarios del parseo con lotes reales de Meta (anonimizados) por tipo, de la firma, de los límites de texto y de la regla de la etiqueta.
- Meta falso (`metatest`) para Graph y Instagram: verificación, suscripción, envío, perfil, renovación y errores (`190`, límite, ventana).
- Integración: alta de las dos bandejas, entrante → conversación, respuesta, eco propio y eco externo, lectura, reacción, ventana cerrada con y sin etiqueta, token inválido y renovado.
- Aislamiento entre empresas (registro de módulos de `tests/isolation`) y concurrencia (dos mensajes de un cliente nuevo, eco y envío a la vez).
- E2E: crear la bandeja de Messenger con el Meta falso, recibir, contestar y ver el eco.

## 12. Criterios de aceptación
- Un mensaje de Messenger o de Instagram aparece en la bandeja con el nombre del cliente y se contesta desde omni.
- Lo que el equipo contesta desde la app de Meta aparece una sola vez.
- Con la ventana cerrada el composer no ofrece texto, salvo con la etiqueta activada y dentro de 7 días.
- Un token rechazado se ve en la pestaña Conexión y se cambia sin tocar Meta.
- `make check` en verde y el CI completo en GitHub.

## 13. Rollout
- Detrás de `MESSENGER_ENABLED` e `INSTAGRAM_ENABLED`. `make meta-fake` levanta el Meta falso para probar en local; la guía `docs/guides/channels/MESSENGER_INSTAGRAM.md` explica la app de Meta real.

## 14. Clarificaciones
- P: ¿Quién aprueba? → R: Diego pidió que revise y apruebe yo (2026-12-24). Revisadas el 2026-12-26:
  1. **Alta manual pegando datos** (como WhatsApp), no OAuth: el OAuth necesita una app de Meta de la instalación revisada por Meta, y omni aún no tiene servidor público.
  2. **Instagram solo con Instagram Login** (`graph.instagram.com`): es la ruta que Meta recomienda hoy y no obliga a tener una página de Facebook.
  3. **Una app de Meta por bandeja** con su URL de webhook. Compartir una app entre varias páginas queda para otra spec.
  4. **Ecos incluidos**, con el id de omni en `metadata` y espera de hasta 2 minutos.
  5. **Etiqueta `HUMAN_AGENT` por bandeja**, apagada por defecto y solo para personas.
  6. **Mensaje borrado**: se marca como borrado y el texto original queda solo para administradores durante la retención normal. **Ajustada:** el texto se borra; queda solo «Mensaje borrado», porque el cliente lo quitó a propósito y guardarlo contradice lo que espera.
  7. **Perfil por job** con tres reintentos y nombre por defecto.
  8. **Renovación diaria del token de Instagram** a partir de 7 días desde la anterior.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- **Primera entrega (este PR):** alta y verificación con suscripción de la app, webhooks firmados, entrantes (texto, archivos, publicaciones compartidas como enlace, menciones en historias como imagen, botones, reacciones), entregas de Messenger y lecturas de Instagram, respuestas de texto en los dos canales y archivos en Messenger, perfil por job, ventana de 24 h, `190` y renovación del token de Instagram.
- **Segunda entrega, parte 1:** ecos (§5.4) y los tipos `share`, `story_mention`, `story_reply` y `deleted`. Cada envío lleva `metadata = "omni:<id>"`; el eco de un envío de omni (por su `mid` guardado, por esa metadata o por el `mid` de un archivo enviado) se descarta como `own_echo`. Un eco sin nada de eso espera hasta 2 minutos (`channels.EchoWait`, reintentos de 30 s) y después se guarda como mensaje del canal (`sender_type = 'channel'`, ya `sent`, sin autor) en la conversación activa del contacto, si no en la última resuelta (sin reabrirla), y si no hay ninguna, en una nueva. No toca `last_inbound_at`, no dispara reglas ni asignación y no cuenta en los informes ni en el SLA. Un mensaje borrado pierde su texto y queda `deleted`; sus archivos se conservan.
- **Segunda entrega, parte 2:** la etiqueta `HUMAN_AGENT` (§5.2) y las reacciones salientes en Instagram. El interruptor vive en la bandeja (`inboxes.human_agent_tag`, en `PATCH /inboxes/{id}`, con `409 capability_unsupported` en canales sin `human_agent_window_hours`) y no en `config` de la conexión: es un ajuste de la bandeja como la asignación automática, y así entra en el registro de auditoría. Pasadas las 24 h la ventana queda `open` sin `closes_at` y con `human_agent_closes_at`; solo una persona puede enviar (las reglas y el asistente reciben `reply_window_closed`) y el envío sale con `messaging_type = MESSAGE_TAG` y `tag = HUMAN_AGENT`. Instagram solo acepta el corazón como reacción (`reaction = love`); cualquier otro emoji falla con `invalid_reaction`. Messenger sigue sin reacciones salientes.
- Las lecturas de Messenger por `watermark` llegaron con la [spec 0081](../0081-messenger-read-watermark/spec.md). Los archivos salientes en Instagram llegaron con la [spec 0074](../0074-instagram-files/spec.md).
- Las lecturas de Messenger llegan con una marca de tiempo (`watermark`) y no con el id del mensaje; desde la spec 0081 marcan leídos los mensajes de ese contacto hasta esa hora.
- Instagram no recibe archivos: la API de Instagram con inicio de sesión de Instagram solo los toma por un enlace público, y omni todavía no lo da. La capacidad `FileFits` de Instagram dice que no.
- Messenger recibe los archivos en la misma llamada (`filedata` multipart), uno por mensaje, y el texto va después.
- La renovación del token de Instagram va dentro del chequeo de salud (0023): el primer chequeo guarda la fecha y, pasados 7 días, Meta lo renueva y omni lo guarda con `RenewCredentials`.
- El perfil lo pide el job `meta.profile`, que la recepción encola en la misma transacción cuando el contacto llega sin nombre; si Meta no lo comparte, el contacto queda sin nombre y no se reintenta.
- Los códigos de error: `190` invalida las credenciales; `2`, `4`, `17`, `32`, `613` y `80006` se reintentan; el resto (por ejemplo `551` o `10`/`2018278`) es un fallo permanente con ese código.
