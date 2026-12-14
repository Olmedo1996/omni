# Cómo resuelve Chatwoot el canal de Telegram

> **Para la spec:** [0021 · Canal Telegram](../../specs/0021-telegram/spec.md) · Fecha: **2026-12-14**
> **Versión de referencia:** Chatwoot `v4.20.3` (copia local de solo lectura). No se ha leído `enterprise/`. No se copia código: se describe el comportamiento y se cita `ruta:línea @v4.20.3`.
> **Fuera del alcance de este análisis:** Telegram Business (mensajes de una cuenta personal conectada al bot), teclados de botones (`input_select`) y envío de adjuntos.
> **Documentación de Telegram consultada el 2026-12-14:** [Bot API](https://core.telegram.org/bots/api) (versión 10.5, del 2026-11-22): `setWebhook`, `Update`, `Message`, `getWebhookInfo` y la forma de las peticiones.

## 1. Flujo observable

**Hechos verificados (ruta:línea @v4.20.3)**

1. **Alta.** El administrador pega el token del bot. Al crear el canal, Chatwoot llama a `getMe`; si falla, el token no se acepta, y si va bien guarda el `username` como nombre del bot (`app/models/channel/telegram.rb:26,85-93`). El token es único en la tabla y solo se cifra si la instalación tiene claves configuradas (`telegram.rb:20-21,27`).
2. **Registro del webhook.** En **cada guardado** del canal (callback `before_save`), Chatwoot borra el webhook y lo vuelve a crear con `setWebhook` hacia `FRONTEND_URL/webhooks/telegram/<token del bot>` (`telegram.rb:28,95-102`). No envía `secret_token`, `allowed_updates` ni `drop_pending_updates`.
3. **Recepción.** La ruta lleva el token del bot (`config/routes.rb:756`). El controlador no comprueba ninguna cabecera: encola un job con todos los parámetros y responde `200`. Si el update es un `callback_query`, contesta en la misma respuesta con `answerCallbackQuery` (`app/controllers/webhooks/telegram_controller.rb:2-10`).
4. **Resolución del canal.** El job busca el canal por el token del bot de la URL. Si no existe o la cuenta está inactiva, deja un aviso en el log que **incluye el token** (`app/jobs/webhooks/telegram_events_job.rb:7,26-32`). Las ediciones (`edited_message`) van a un servicio de actualización y todo lo demás al de entrada (`:38-42`).
5. **Entrada.** Solo procesa chats privados; los grupos se ignoran (`app/services/telegram/incoming_message_service.rb:10-12`). Crea o encuentra el contacto con `from.id` como identificador en la bandeja (`:40-45`). Pide la foto de perfil a Telegram en **cada mensaje** mientras el contacto no tenga avatar (`:62-67`). Reutiliza la última conversación no resuelta, o la última a secas si la bandeja tiene «una sola conversación», y si no hay crea una (`:79-90`). Guarda el mensaje con `message_id` como `source_id` (`:24-35`).
6. **Adjuntos de entrada.** Se descargan dentro del mismo job, antes de guardar el mensaje: pide la ruta del fichero a Telegram y lo baja (`incoming_message_service.rb:144-166`). Tipos: foto (la mayor), miniatura del sticker, vídeo y nota de vídeo, voz y audio, documento, ubicación, lugar y contacto (`:124-142,168-175`).
7. **Ediciones.** Busca el contacto por `chat.id`, toma **la última conversación** del contacto y dentro de ella el mensaje con ese `message_id`, y sobrescribe el texto o el pie. Cualquier error solo se registra en el log (`app/services/telegram/update_message_service.rb:7-39`).
8. **Envío.** `sendMessage` con `parse_mode: HTML` (el texto se convierte de Markdown a un HTML saneado), un teclado de botones si el mensaje lo tiene, la respuesta citada y el `business_connection_id` (`telegram.rb:104-110,150-170`). El `chat_id` sale de los atributos de la conversación (`:71-73`). El `message_id` devuelto se guarda como `source_id`.
9. **Fallos de envío.** Si Telegram responde `ok: false`, el mensaje pasa a `failed` con «código, descripción» (`telegram.rb:62-69`). No distingue un límite (`429`) de un bot bloqueado (`403`) ni de un token revocado (`401`).

**Suposiciones**
- Como el webhook se recrea con `deleteWebhook` + `setWebhook` en cada guardado, inferimos que cambiar el nombre de la bandeja también llama a Telegram, y que si Telegram falla en ese momento el guardado falla (el callback añade un error al modelo).

## 2. Modelo de datos

**Hechos verificados**
- `channel_telegram` guarda `bot_token` (único) y `bot_name` (`telegram.rb:21-27`).
- El contacto se identifica en la bandeja con `contact_inboxes.source_id = from.id`, con índice único `(inbox_id, source_id)` (`db/schema.rb:839`).
- El `chat_id` y el `business_connection_id` se guardan en `additional_attributes` de la **conversación** (`incoming_message_service.rb:109-114`), no del contacto.
- `messages.source_id` tiene un índice **no único** (`db/schema.rb:1545`), y no hay ninguna restricción de «una conversación activa por contacto y bandeja».

## 3. Garantías y fallos

| Punto | Qué hace Chatwoot | Consecuencia |
|---|---|---|
| Autenticidad del webhook | Solo el token del bot en la URL, sin `secret_token` (`telegram.rb:97-100`; `telegram_controller.rb:2-3`) | Quien vea la URL (logs de un proxy, historial) tiene **el token del bot**: puede inyectar mensajes y además controlar el bot |
| Secretos en logs | El aviso de canal no encontrado incluye el token (`telegram_events_job.rb:30`) | El token acaba en el agregador de logs |
| Reentregas | No mira `update_id` ni el `message_id` antes de guardar, y `source_id` no es único (`incoming_message_service.rb:24-35`; `db/schema.rb:1545`) | Cada reintento de Telegram crea un mensaje repetido y dispara las automatizaciones otra vez (issue #15450, ver [chatwoot-issues](chatwoot-issues.md)) |
| Primer mensaje doble | Busca y crea la conversación sin guarda en la BD (`incoming_message_service.rb:79-90`) | Un álbum de fotos o dos mensajes seguidos pueden abrir dos conversaciones |
| Red dentro del proceso | Descarga adjuntos y pide el avatar dentro del job de entrada (`:62-67,144-166`); llama a Telegram en un callback del modelo (`telegram.rb:28,95-102`) | Un Telegram lento frena la cola de entrada; un fallo de red al guardar la bandeja rompe el guardado |
| Errores de envío | Sin clasificar ni reintentar (`telegram.rb:62-69`) | Un `429` pasajero queda como fallo definitivo; un token revocado no se distingue de un cliente que bloqueó al bot |
| Ediciones | Sobrescribe el texto del mensaje de **la última conversación** del contacto, sin comprobar el orden (`update_message_service.rb:23-39`) | Si el mensaje editado está en una conversación anterior no se encuentra; dos ediciones desordenadas dejan la vieja |
| Tipos de update | Recibe todos los que Telegram mande por defecto (no fija `allowed_updates`) | Llega tráfico que luego se descarta |

## 4. Qué haremos distinto en omni

| Tema | omni | Dónde |
|---|---|---|
| URL del webhook | Token aleatorio propio en la URL (como el resto de canales), nunca el token del bot | Spec 0021 §5.1, spec 0008 |
| Autenticidad | `secret_token` aleatorio por conexión; la cabecera `X-Telegram-Bot-Api-Secret-Token` se compara en tiempo constante y sin ella `401` | Spec 0021 §5.1 |
| Registro del webhook | Llamada explícita a `setWebhook` **después** de confirmar la transacción, con `allowed_updates=["message"]`; estado del registro visible y botón para repetirlo. Nunca en un callback ni dentro de una transacción | Spec 0021 §4, §5.1 |
| Idempotencia | Recibo por evento y mensaje único en PostgreSQL. El id del evento es `chat.id:message_id` y no `update_id`, que Telegram reinicia al azar tras una semana sin updates | Spec 0021 §5.3, §6; spec 0010 |
| Conversación | Índice único parcial de conversación activa | ADR-0029 |
| Red en la entrada | Ninguna: el job de proceso solo escribe en la BD. Sin avatar ni descarga de adjuntos en esta spec | Spec 0021 §2 |
| Errores de envío | Clasificados: `429` y `5xx` se reintentan; `401` marca las credenciales inválidas; `403` es «el cliente bloqueó al bot»; tiempo agotado tras enviar queda `unknown` | Spec 0021 §5.4 |
| Logs | Nunca el token, el secreto, el texto ni el cuerpo | Spec 0021 §10 |
| Formato de salida | Texto plano, sin `parse_mode`: lo que escribe el agente llega tal cual y un `<` no rompe el envío | Spec 0021 §5.4 |

## 5. Preguntas abiertas
1. **Ediciones del cliente:** Chatwoot las aplica; omni no tiene aún el concepto de mensaje editado. ¿Se aplican ya o en la spec de mensajería enriquecida (con respuestas citadas y reacciones)? Decidido en la spec 0021 §14.
2. **Grupos:** Chatwoot los ignora. ¿Hace falta atender grupos de Telegram en la beta? Decidido en la spec 0021 §14.
3. **Telegram Business** (el bot contesta desde la cuenta personal del negocio): ¿entra en la beta? Decidido en la spec 0021 §14.
