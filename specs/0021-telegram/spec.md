# 0021 · Canal Telegram

**Estado:** Approved (decisiones de §15 tomadas con las recomendaciones, por encargo de Diego del 2026-12-14) · **Módulo dueño:** channels (adaptador `telegram`; cambios en integrations, inboxes y bootstrap) · **Depende de:** 0008, 0010, 0011, 0012, 0017, 0020 · **Fecha:** 2026-12-14

> Backlog: línea 0019 `channel-telegram` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). La carpeta usa el siguiente número libre (ver la nota de la 0019). Segundo canal real de la beta privada (H3), después de WhatsApp.
> Referencias: [guía de Telegram](../../docs/guides/channels/TELEGRAM.md), [ADR-0007](../../docs/adr/0007-channel-providers.md), [ADR-0028](../../docs/adr/0028-initial-channels.md), [ADR-0029](../../docs/adr/0029-single-active-conversation.md), [ADR-0040](../../docs/adr/0040-encrypted-provider-credentials.md), [MESSAGING_AND_CHANNELS](../../docs/MESSAGING_AND_CHANNELS.md), [chatwoot-issues](../../docs/research/chatwoot-issues.md) #15450, [chatwoot-telegram](../../docs/research/chatwoot-telegram.md) (cómo lo resuelve Chatwoot v4.20.3). Documentación de Telegram consultada el 2026-12-14: [Bot API](https://core.telegram.org/bots/api) (versión 10.5). Solo comportamiento; no se copia código de Chatwoot.

## 1. Problema
Muchos negocios de la beta atienden también por Telegram, y es el canal real más barato de probar: gratis, sin verificación de empresa, sin plantillas ni ventana de 24 h. Chatwoot lo ofrece, pero pone el token del bot en la URL del webhook sin `secret_token` (quien vea la URL controla el bot), escribe ese token en los logs, no deduplica las reentregas (#15450) y llama a Telegram dentro de callbacks y jobs de entrada ([chatwoot-telegram §3](../../docs/research/chatwoot-telegram.md#3-garantías-y-fallos)). Esta spec añade el adaptador sobre el núcleo de las specs 0010–0012 y la experiencia de la 0020.

## 2. Objetivos / No objetivos
**Objetivos**
- Proveedor `telegram` en integrations: un administrador crea una bandeja pegando **solo el token del bot** que da @BotFather; omni lo verifica con `getMe`.
- omni **registra el webhook él mismo** (`setWebhook` con `secret_token` y `allowed_updates`) después de guardar la bandeja, muestra si quedó registrado y permite repetirlo.
- Entrantes de chats privados: texto; el resto de tipos (foto, vídeo, audio, voz, documento, sticker, ubicación, contacto) como mensaje con texto de sustitución y pie, igual que WhatsApp (0020 §5.3).
- Salientes: texto libre (sin ventana ni plantillas), en texto plano.
- Errores de Telegram clasificados: reintento, permanente, credenciales inválidas o `unknown`.
- Base pública de los webhooks configurable (`PUBLIC_BASE_URL`), para probar con un túnel; también la usa WhatsApp.
- Un Telegram falso (`make telegram-fake`) para probar en local sin crear un bot y para el E2E.

**No objetivos** (specs propias, ver §14)
- Ediciones de mensajes del cliente: spec de mensajería enriquecida (con respuestas citadas y reacciones, decidida en la 0020).
- Grupos, supergrupos y canales de Telegram.
- Telegram Business (el bot responde desde la cuenta personal del negocio).
- Descargar y guardar adjuntos, y enviar media: spec de adjuntos, la siguiente después de esta.
- Foto de perfil del contacto.
- Botones (teclados en línea) y `callback_query`.
- Borrar el webhook en Telegram al desconectar la bandeja.

## 3. Actores, tenant y permisos
- **Administrador** (`inboxes.manage`): crea la bandeja de Telegram, ve el bot conectado y el estado del webhook, repite el registro y cambia el token.
- **Miembro del inbox** (`conversations.write`, ADR-0030 y `reply_policy`): contesta con texto.
- **Telegram**: llama al webhook. El tenant sale **solo** de la conexión que resuelve el token de la URL; el `secret_token` de la cabecera confirma que la llamada viene de Telegram. Nada del cuerpo elige tenant ni conexión.

## 4. Flujos
### Principal
1. El administrador crea el bot en Telegram con @BotFather (`/newbot`) y copia el token.
2. En omni abre Ajustes → Bandejas → Nueva → Telegram y pega el token.
3. omni valida el formato (`<id del bot>:<secreto>`), genera un `secret_token` aleatorio y, fuera de la transacción, llama a `getMe`: el token sirve y el `id` devuelto es el del token. Guarda la conexión (credenciales cifradas, ADR-0040) con `@usuario` y nombre del bot en `config`, y crea la bandeja.
4. **Después de confirmar la transacción**, omni llama a `setWebhook` con la URL `<base pública>/webhooks/telegram/<token de omni>`, el `secret_token` y `allowed_updates=["message"]`. Guarda el resultado del registro (§5.1).
5. La pestaña Conexión muestra el bot (`@usuario`, con enlace a `t.me/<usuario>`), la URL del webhook y «Webhook registrado en Telegram».
6. El cliente abre el bot y escribe. Telegram hace `POST` con la cabecera `X-Telegram-Bot-Api-Secret-Token`; omni la compara en tiempo constante, guarda un recibo y responde `200` (flujo de la 0010). El job crea o reusa identidad, contacto y conversación (0011) y el mensaje aparece en la bandeja en tiempo real (0013).
7. El agente contesta. El envío va por job (0012): `sendMessage` con el `chat_id` del cliente y el texto tal cual. El mensaje queda «enviado» (Telegram no informa de entregado ni leído a los bots).

### Alternativos y de fallo
- Token con otro formato: `422` con el campo marcado, sin llamar a Telegram. Token rechazado por `getMe` (`401`/`404`): `422 credentials_rejected`. Telegram caído: `503 provider_unavailable`. Bot ya conectado en esta empresa: `409` con su bandeja; en otra: `409 connection_in_use` (0008).
- `setWebhook` falla: la bandeja **se crea igual** y la pestaña Conexión muestra el motivo y el botón «Registrar de nuevo»:
  - `url_rejected`: Telegram no acepta la URL (no es `https` pública, puerto no permitido, no responde). Típico en local sin túnel; el texto lo explica y enlaza la guía.
  - `credentials_rejected`: el token dejó de valer entre `getMe` y `setWebhook`.
  - `unavailable`: Telegram no respondió o devolvió `429`/`5xx`.
- Cabecera ausente o distinta: `401` sin recibo y con log de aviso (sin cuerpo ni cabecera). Cuerpo que no es un `Update`: `400`.
- Update de un grupo, supergrupo o canal, o de un tipo no pedido: `200` sin recibo, contado en métrica.
- Mensaje con `message_id = 0` (mensajes efímeros o programados según la doc): se ignora y se cuenta.
- Envío con Telegram limitando (`429`) o con `5xx` o error de red **antes** de enviar: se reintenta con espera creciente (River).
- Tiempo agotado **después** de enviar: `unknown`, sin reintento automático (Telegram no tiene clave de idempotencia; mismo criterio que la 0020).
- El cliente bloqueó el bot o borró su cuenta (`403`): fallo permanente `blocked`.
- Token revocado en @BotFather (`401`): fallo permanente, la conexión pasa a credenciales inválidas (mecanismo de la 0020 §6) y la pestaña Conexión pide un token nuevo. Al pegarlo, omni vuelve a registrar el webhook con la **misma URL** y un `secret_token` nuevo.
- `400` (chat no encontrado, texto vacío tras recortar…): fallo permanente con un código fijo (`chat_not_found` o `bad_request`). Nunca se guarda la descripción de Telegram.

## 5. Reglas de negocio e invariantes
### 5.1 Conexión y webhook
- El token del bot tiene la forma `<id>:<secreto>`; el `id` (dígitos) es el `external_id` de la conexión, único entre conexiones activas de toda la plataforma. Un bot solo tiene un webhook a la vez en Telegram, así que dos bandejas con el mismo bot se pisarían.
- Campos: `credentials.bot_token` (el único que escribe la persona) y `credentials.webhook_secret` (lo genera omni: 32 bytes aleatorios en base64url, 43 caracteres del alfabeto que acepta Telegram). `config.bot_username` y `config.bot_name` salen de `getMe`. Los secretos nunca vuelven en la API.
- Cambiar el token genera un `webhook_secret` nuevo; omni vuelve a registrar el webhook justo después de guardar. Los updates que Telegram tenga en vuelo con el secreto anterior reciben `401` y Telegram los reintenta.
- **Base pública de los webhooks:** `PUBLIC_BASE_URL` si está definida (la URL del túnel en local, el dominio público en producción); si no, `APP_PUBLIC_URL`. La usan la URL que muestra la pestaña Conexión de todos los canales y el registro en Telegram. En producción debe ser `https`.
- **Registro del webhook** (nueva capacidad genérica `webhook_registration`): el proveedor que la tiene registra su webhook en el proveedor. omni lo hace después de confirmar la transacción al crear la bandeja, al reconectarla, al cambiar credenciales y cuando el administrador pulsa «Registrar de nuevo». Nunca dentro de una transacción ni en el job de entrada. El resultado se guarda en la conexión (`registered` o `failed` con un código de §4 y la hora); antes del primer intento el estado es `pending`.
- `setWebhook` se llama con `url`, `secret_token`, `allowed_updates=["message"]` y sin `drop_pending_updates`: los mensajes que el bot recibió mientras no había webhook (hasta 24 h) se entregan.

### 5.2 Entrantes
- Solo se procesan los updates `message` de chats con `chat.type = "private"`. El resto se responde `200` y se cuenta.
- `EventID` y `MessageID`: `<chat.id>:<message_id>`. `message_id` es único dentro de su chat y no cambia en las reentregas; **no** se usa `update_id`, porque Telegram lo reinicia al azar tras una semana sin updates y podría chocar con un recibo antiguo.
- `ContactRef`: `from.id` (estable; en un chat privado coincide con `chat.id`). `ContactName`: `first_name` + `last_name`; si no hay, `@username`. Telegram no da el teléfono.
- `OccurredAt`: `date` del mensaje.
- Texto: `text`, o `caption` para la media. Tipos sin soporte completo (mismos `content_type` de la 0020): `photo` → `image`; `video`, `video_note` y `animation` → `video`; `voice` y `audio` → `audio`; `document` → `document` (texto: nombre del fichero + pie); `sticker` → `sticker` (texto: el emoji del sticker); `location` y `venue` → `location` (texto: nombre del lugar o coordenadas); `contact` → `contacts`; cualquier otro mensaje → `unsupported`.
- Un álbum llega como varios updates con el mismo `media_group_id`: cada foto es un mensaje y todos caen en la misma conversación (ADR-0029).

### 5.3 Salientes
- Texto de 1 a 4096 caracteres (límite de `sendMessage`), comprobado antes de guardar con la capacidad `max_text_length` (0020).
- Texto plano, sin `parse_mode`: lo que escribe el agente llega tal cual. `link_preview_options.is_disabled = true`, como WhatsApp (`preview_url: false`).
- `chat_id` = `ContactRef`. El `message_id` devuelto se guarda como `provider_message_id` con la forma `<chat_id>:<message_id>`.
- Sin estados de entrega posteriores: el mensaje queda en `sent` al aceptarlo Telegram.
- Clasificación de errores (por `error_code` HTTP, nunca por el texto salvo para elegir un código fijo de `400`):

| Respuesta de Telegram | Resultado |
|---|---|
| `429` (con `retry_after`), `5xx`, error de red antes de escribir | Reintento (River) |
| Tiempo agotado o conexión cortada después de escribir, `2xx` sin `message_id` | `unknown` |
| `401`, `404` (token no válido) | Credenciales inválidas (una vez por versión) + `failed` `credentials_invalid` |
| `403` | `failed` `blocked` |
| `400` | `failed` `chat_not_found` o `bad_request` |
| Otro | `failed` `rejected` |

## 6. Concurrencia e idempotencia
| Qué puede pasar a la vez o repetirse | Mecanismo |
|---|---|
| Telegram reentrega el mismo update | `webhook_receipts UNIQUE (channel_connection_id, provider_event_id)` + `ON CONFLICT DO NOTHING` (0010) |
| El mismo mensaje en dos updates distintos | `messages` único por `(tenant_id, channel_connection_id, provider_message_id)` (0012) |
| Álbum o dos mensajes seguidos del primer contacto | Índice único parcial de conversación activa (ADR-0029): 1 conversación |
| Reintento del job de envío | Solo envía si el mensaje sigue `pending` (`FOR UPDATE`); tiempo agotado tras enviar → `unknown` |
| Varios envíos con el token revocado a la vez | `MarkCredentialsInvalid` con `credentials_version` (0020 §6): un cambio, un evento |
| Dos «Registrar de nuevo» a la vez, o uno durante un cambio de token | Cada registro lee las credenciales vigentes y escribe su resultado con `UPDATE … WHERE credentials_version = $leída`; el de un token viejo no pisa el estado del nuevo. Telegram se queda con la última llamada, que siempre lleva el secreto vigente |

Ninguna llamada a Telegram ocurre dentro de una transacción.

## 7. Contratos
**API (OpenAPI)**
| Operación | Detalle |
|---|---|
| `POST /webhooks/telegram/{token}` | Cabecera `X-Telegram-Bot-Api-Secret-Token`. `200`, `400`, `401`, `404` (token desconocido), `429`. Sin `GET` de verificación. |
| `POST /api/v1/inboxes` con `provider: "telegram"` | `credentials.bot_token`. `422 credentials_rejected`, `409 connection_in_use`, `503 provider_unavailable` (0008). La respuesta ya trae el resultado del registro del webhook. |
| `POST /api/v1/inboxes/{id}/webhook-registration` | Nuevo, genérico: vuelve a registrar el webhook en el proveedor y devuelve la bandeja con el resultado. `inboxes.manage`, límite de la política de conexión (`429`). `409 not_connected`, `409 inbox_archived`, `409 capability_unsupported` (el proveedor no registra webhooks), `404`. Un fallo de Telegram **no** es un error HTTP: es `webhook_registration.state = failed`. |
| `PUT /api/v1/inboxes/{id}/credentials` | El de la 0020. En Telegram pide `bot_token`; tras guardar vuelve a registrar el webhook. `422 external_id_mismatch` si el token es de otro bot. |
| `Connection` (schema) | + `webhook_registration: {state: pending\|registered\|failed, code, at}`, solo para proveedores con la capacidad. `config` lleva `bot_username` y `bot_name`. |
| `Provider.capabilities` | + `webhook_registration` (boolean). |

**Eventos realtime:** los de la 0012 y 0013, e `inbox.updated` cuando cambia el registro del webhook o la salud. Solo ids.

## 8. Datos
- `channel_connections`: `webhook_state text NULL CHECK (IN ('registered','failed'))`, `webhook_state_code text NULL` (código fijo, ≤ 64), `webhook_state_at timestamptz NULL` (migración nueva, aditiva).
- Sin tablas nuevas. El `webhook_secret` va dentro de las credenciales cifradas.

| Concepto | Chatwoot | omni | Por qué cambia |
|---|---|---|---|
| URL del webhook | Lleva el token del bot | Token aleatorio de omni | La URL aparece en logs de proxies: no debe dar el control del bot |
| Autenticidad | Ninguna | `secret_token` por conexión, comparado en tiempo constante | Nadie sin el secreto inyecta mensajes |
| Reentregas (#15450) | Mensaje repetido | Recibo y mensaje únicos en PostgreSQL | Un reintento de Telegram no duplica ni redispara reglas |
| Registro del webhook | `deleteWebhook` + `setWebhook` en cada guardado, dentro del callback | `setWebhook` explícito tras la transacción, con estado visible y reintento | Guardar el nombre no llama a Telegram; un fallo de red no rompe el alta |
| Tipos de update | Todos | Solo `message` | Menos tráfico inútil |
| Red en la entrada | Avatar y adjuntos dentro del job | Ninguna | La cola de entrada no depende de la latencia de Telegram |
| Errores de envío | Todo es `failed` | Reintento, `unknown`, `blocked`, credenciales inválidas | Un `429` pasajero no es un fallo y un token revocado se avisa |
| Token en logs | Sí, cuando no encuentra el canal | Nunca | Es la contraseña del bot |
| Formato | HTML convertido desde Markdown | Texto plano | Lo que se escribe es lo que llega; un `<` no rompe el envío |

## 9. UX
- **Nueva bandeja → Telegram:** un campo «Token del bot» con ayuda («Te lo da @BotFather al crear el bot con /newbot») y enlace a la guía.
- **Pestaña Conexión:** bot `@usuario` con enlace a `t.me/<usuario>`, nombre del bot, URL del webhook (solo lectura), estado del registro: «Webhook registrado en Telegram» con la hora, o el motivo del fallo en lenguaje claro y el botón «Registrar de nuevo». Con credenciales inválidas, el aviso y el campo para pegar un token nuevo de la 0020.
- **Composer:** sin ventana ni plantillas (las capacidades lo dicen); contador hasta 4096.
- **Mensajes fallidos:** `blocked` → «El cliente bloqueó el bot o borró su cuenta de Telegram»; `chat_not_found` → «Telegram no encuentra este chat».
- Todo en es/en; sin textos fijos.

## 10. Observabilidad y auditoría
- Métricas: `telegram_webhook_updates_total{kind}` (`message`, `ignored_chat`, `ignored_update`), `telegram_send_total{outcome}`, `telegram_send_duration_seconds`, `telegram_api_errors_total{code}`, `integrations_webhook_registrations_total{provider,result}`.
- Logs: tenant, conexión, código de error. **Nunca** el token del bot (va en la ruta de la API de Telegram: el cliente HTTP no registra URLs), el `secret_token`, texto de mensajes, nombres ni cuerpos.
- Auditoría: alta, cambio de token, registro del webhook (resultado), cambio de salud.

## 11. Tests
- **Unitarios:** formato del token y `external_id`; `secret_token` del alfabeto y longitud de Telegram; parseo de cada tipo de update con fixtures saneados en `channels/telegram/testdata/`; grupos y canales ignorados; `message_id = 0` ignorado; cabecera correcta, ausente y distinta; mapa de errores de Telegram → reintento / permanente / `unknown` / credenciales; base pública de los webhooks.
- **Integración (Testcontainers + Telegram falso):** alta con `getMe` y registro del webhook con la URL, el secreto y `allowed_updates`; registro fallido → bandeja creada con `failed`; «Registrar de nuevo» → `registered`; entrante → conversación → respuesta → `sent`; `401` en el envío → credenciales inválidas una vez con 5 envíos a la vez; cambio de token → nuevo secreto registrado, misma URL; `403` → `blocked`.
- **Concurrencia:** mismo update ×10 en paralelo → 1 mensaje, 1 evento realtime; álbum de 5 fotos del primer mensaje → 1 conversación.
- **Aislamiento de tenant** (`tests/isolation`): `POST /inboxes/{id}/webhook-registration` de otra empresa → `404`; la operación nueva se declara en el registro de la suite.
- **Telegram falso:** `cmd/faketelegram` (`make telegram-fake`) sirve en `127.0.0.1:9098` el mismo servidor de los tests de integración, con un bot y endpoints de control (`/_fake/inbound`, `/_fake/sent`, `/_fake/token`). Entrega los updates a la URL registrada con el secreto, también por `http`.
- **E2E (Playwright, con Telegram falso):** crear la bandeja, ver el bot y el webhook registrado, recibir un mensaje, contestar y ver que el Telegram falso lo recibió.

## 12. Criterios de aceptación
- [ ] Dado un token válido, cuando un administrador crea la bandeja, entonces la conexión guarda el bot y Telegram tiene registrado el webhook con la URL de omni, el secreto y solo `message`.
- [ ] Dado que Telegram rechaza la URL, entonces la bandeja existe, la pestaña Conexión dice por qué y «Registrar de nuevo» lo resuelve cuando la URL ya es válida.
- [ ] Dado un `POST` sin la cabecera del secreto o con otra, entonces `401` y ningún recibo.
- [ ] Dado el mismo update 10 veces en paralelo, entonces hay 1 mensaje y 1 evento realtime.
- [ ] Dado un mensaje de un grupo, entonces no se crea nada y se cuenta.
- [ ] Dado un mensaje del cliente, cuando el agente contesta, entonces Telegram recibe un `sendMessage` en texto plano y el mensaje queda «enviado».
- [ ] Dado un token revocado, entonces el envío falla, la conexión pasa a credenciales inválidas una vez y, al pegar un token nuevo, el webhook se registra otra vez con la misma URL.
- [ ] Dado un cliente que bloqueó el bot, entonces el mensaje queda `failed` con `blocked` y la interfaz lo explica.
- [ ] Ningún log contiene el token del bot, el secreto, texto de mensajes ni cuerpos.
- [ ] La guía `docs/guides/channels/TELEGRAM.md` lleva de cero a un mensaje real en la bandeja, con el Telegram falso y con un bot real.

## 13. Rollout
- El proveedor se registra solo con `TELEGRAM_ENABLED=true`. Apagado, no aparece al crear bandejas y su webhook responde `404`.
- `TELEGRAM_API_BASE_URL` solo para el Telegram falso (pruebas); en producción se rechaza.
- `TELEGRAM_BOT_TOKEN` queda solo para `scripts/channels/telegram.sh` (diagnóstico); `TELEGRAM_WEBHOOK_SECRET` y `make telegram-webhook` desaparecen, porque omni registra el webhook de cada bandeja con su propio secreto.
- Migración solo aditiva. Se actualizan `docs/channels/CAPABILITIES.md` (columna telegram, versión de la Bot API y fecha) y la guía del canal.

## 14. Clarificaciones
- **2026-12-14 (Diego):** antes de cada spec se analiza cómo lo hace Chatwoot ([chatwoot-telegram](../../docs/research/chatwoot-telegram.md)). De ese análisis salen el `secret_token`, la URL sin el token del bot, el registro explícito tras la transacción, los ids sin `update_id`, la clasificación de errores y la tabla de §8.
- **2026-12-14 (Diego):** «una vez terminada procede a implementarlo, sin necesidad de aprobación mía, vayamos con tus mejores recomendaciones». Las preguntas de §15 se deciden con la recomendación, cada una con su motivo.

## 15. Preguntas abiertas (decididas el 2026-12-14 con la recomendación)
1. **Ediciones del cliente.** Decisión: no se aplican en esta spec y no se piden a Telegram. Van a la spec de mensajería enriquecida, junto con respuestas citadas y reacciones (0020 §14): las tres necesitan el mismo cambio en el núcleo (un mensaje que cambia después de guardarse, con su evento realtime y la marca en la interfaz) y conviene hacerlo una vez para todos los canales.
2. **Grupos de Telegram.** Decisión: fuera. La atención al cliente es 1 a 1; un grupo necesita otra forma de contacto (varios remitentes por conversación) que el núcleo no tiene.
3. **Telegram Business.** Decisión: fuera de la beta. Es para que un negocio conteste desde su cuenta personal con un bot; añade otro identificador por conversación y ecos de mensajes enviados fuera de omni. Se revisa con datos de uso.
4. **¿Crear la bandeja si falla el registro del webhook?** Decisión: sí, con el estado visible y el botón de repetir. En local sin túnel `setWebhook` siempre falla (Telegram exige `https`), y perder lo que el administrador ya escribió es peor que una bandeja que avisa de lo que falta.
5. **Formato de salida.** Decisión: texto plano. Con `parse_mode` cualquier `<` o `_` del agente puede hacer fallar el envío; el formato enriquecido entra con la spec de mensajería enriquecida para todos los canales.
6. **Adjuntos.** Decisión: tarjeta con texto, como WhatsApp (0020 §14); la spec de adjuntos es la siguiente.
