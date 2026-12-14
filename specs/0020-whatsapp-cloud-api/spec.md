# 0020 · Canal WhatsApp Cloud API

**Estado:** Approved (Diego, 2026-12-14) · **Módulo dueño:** channels (adaptador `whatsapp`; cambios en integrations, conversations, contacts y bootstrap) · **Depende de:** 0008, 0010, 0011, 0012, 0017 · **Fecha:** 2026-12-14

> Backlog: línea 0018 `channel-whatsapp` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). La carpeta usa el siguiente número libre (ver la nota de la 0019). Es el primer canal real y el primero de la beta privada (H3).
> Referencias: [guía de WhatsApp](../../docs/guides/channels/WHATSAPP_CLOUD_API.md), [ADR-0007](../../docs/adr/0007-channel-providers.md), [ADR-0028](../../docs/adr/0028-initial-channels.md), [ADR-0040](../../docs/adr/0040-encrypted-provider-credentials.md), [MESSAGING_AND_CHANNELS](../../docs/MESSAGING_AND_CHANNELS.md), [chatwoot-issues](../../docs/research/chatwoot-issues.md) #5433, #13261, #14529, #16451, #16680, [chatwoot-whatsapp](../../docs/research/chatwoot-whatsapp.md) (cómo lo resuelve Chatwoot v4.20.3). Documentación de Meta consultada el 2026-12-14: [Get started](https://developers.facebook.com/documentation/business-messaging/whatsapp/get-started), [Create a webhook endpoint](https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/create-webhook-endpoint) y [Business-scoped user IDs](https://developers.facebook.com/documentation/business-messaging/whatsapp/business-scoped-user-ids/). Solo comportamiento; no se copia código de Chatwoot.

## 1. Problema
Hoy omni solo habla con el simulador. El MVP es para equipos que atienden sobre todo por WhatsApp, y la beta privada empieza cuando un equipo real puede recibir y contestar por WhatsApp desde la bandeja. En Chatwoot el canal funciona, pero con los problemas que la 0010 y la 0011 ya resuelven en el núcleo: duplicados que dependen de locks de Redis (#5433), conversaciones repetidas con álbumes (#13261), estados que bajan de «entregado» a «enviado» (#14529) y un catálogo de plantillas que bloquea la interfaz (#16451). Esta spec añade el adaptador sin tocar esas garantías.

## 2. Objetivos / No objetivos
**Objetivos**
- Proveedor `whatsapp` en integrations: un administrador crea una bandeja de WhatsApp pegando los datos de su app de Meta; omni verifica el token con Meta antes de guardar.
- Webhook propio de cada conexión: verificación `GET` de Meta (`hub.challenge`) y `POST` firmado con `X-Hub-Signature-256`.
- Entrantes: texto y respuestas de botones como texto; el resto de tipos (imagen, audio, vídeo, documento, sticker, ubicación, contacto) como mensaje con un texto de sustitución y su pie de foto (§5.3).
- Salientes: texto libre dentro de la ventana de atención de 24 h y **plantillas aprobadas** con variables de cuerpo dentro y fuera de ella.
- Estados de entrega de Meta (`sent`, `delivered`, `read`, `failed`) monótonos, con el código de error de Meta y la categoría de cobro (`pricing`).
- Ventana de 24 h visible: la conversación dice si está abierta y hasta cuándo; con la ventana cerrada el composer solo ofrece plantillas.
- Salud: un token rechazado por Meta marca la conexión con credenciales inválidas en la pestaña Conexión, y el administrador puede pegar un token nuevo sin cambiar la URL del webhook (parte 2 de la 0017 para este proveedor).

**No objetivos** (specs propias)
- Descargar y guardar adjuntos, y enviar media: spec de adjuntos, justo después de Telegram (almacenamiento S3 de [ADR-0032](../../docs/adr/0032-valkey-and-generic-s3.md)). Ver §14.
- Crear o editar plantillas desde omni; plantillas con cabecera de media o botones. Ver §14.
- Alta con *Embedded Signup* (cada empresa conecta su número con un clic): necesita *App Review* de Meta, Fase 5. Ver §14.
- Marcar como leído en WhatsApp (doble check azul) e indicador «escribiendo». Ver §14.
- Responder citando un mensaje (`context`) y reacciones: spec de mensajería enriquecida para todos los canales. Ver §14.
- Unir identidades cuando Meta rota el BSUID de un cliente (mensaje `system`) y usar el BSUID «padre»: spec de contactos.
- Iniciar una conversación nueva desde un contacto (0025) y campañas.
- Modo *coexistence* (el número sigue en la app de WhatsApp Business) y ecos de mensajes enviados fuera de omni.
- Mostrar costes por empresa o bandeja (informes, 0032). Aquí solo se guarda el dato.

## 3. Actores, tenant y permisos
- **Administrador** (`inboxes.manage`): crea la bandeja de WhatsApp, ve la URL del webhook y el token de verificación, prueba la conexión.
- **Miembro del inbox** (`conversations.write`, ADR-0030 y `reply_policy`): contesta con texto o plantilla y ve el estado de la ventana.
- **Meta**: llama al webhook. El tenant sale **solo** de la conexión que resuelve el token de la URL, nunca del cuerpo. Un `phone_number_id` del cuerpo que no es el de la conexión no cambia de tenant: el evento se descarta (§5.1).

## 4. Flujos
### Principal
1. El administrador abre Ajustes → Bandejas → Nueva → WhatsApp y pega `phone_number_id`, `business_account_id`, el **token de acceso** (de usuario de sistema, o el temporal de 24 h para probar) y el **App Secret**.
2. omni normaliza los campos y, fuera de la transacción, hace tres comprobaciones (las mismas que el alta manual de Chatwoot, ver [chatwoot-whatsapp §3](../../docs/research/chatwoot-whatsapp.md#3-garantías-y-fallos)): `GET /{phone_number_id}?fields=display_phone_number,verified_name,quality_rating` (el token sirve), `GET /{business_account_id}/phone_numbers` contiene ese `phone_number_id` (el número es de esa WABA) y `GET /{business_account_id}/message_templates?limit=1` responde (el token puede leer plantillas). Si pasan, guarda la conexión con las credenciales cifradas (ADR-0040) y el número visible en `config`. Genera el token aleatorio de la URL del webhook, que es también el **token de verificación** que se pega en Meta (§5.1).
3. La pestaña Conexión muestra la URL `https://<PUBLIC_BASE_URL>/webhooks/whatsapp/<token>` y el token de verificación, con botones de copiar y los pasos para pegarlos en Meta (Configuración del webhook, campo `messages`).
4. Meta verifica la URL con `GET …?hub.mode=subscribe&hub.verify_token=…&hub.challenge=…`; omni compara en tiempo constante y responde el `challenge` en texto plano.
5. El cliente escribe. Meta hace `POST`; omni verifica la firma sobre el cuerpo crudo **antes** de parsear, guarda un recibo por evento y responde `200` (flujo de la 0010). El job crea o reusa identidad, contacto y conversación (0011) y el mensaje aparece en la bandeja en tiempo real (0013).
6. El agente contesta. El envío va por job (0012): `POST /{phone_number_id}/messages` con `type=text`. El `wamid` devuelto queda como `provider_message_id`; los estados llegan después por el webhook.
7. Pasadas 24 h desde el último mensaje del cliente, la ventana se cierra: el composer muestra «Ventana cerrada» y el selector de plantillas. El agente elige una plantilla aprobada, rellena sus variables y la envía.

### Alternativos y de fallo
- Token o App Secret mal pegados: la verificación de Meta devuelve error de credenciales → `422 credentials_rejected` sin guardar nada (0008). Meta caído → `503 provider_unavailable`.
- El `phone_number_id` no está en esa WABA → `422 phone_not_in_business_account`. El token no puede leer plantillas → `422 credentials_missing_permission`. Cada error con su texto en el formulario.
- Firma inválida → `401` sin recibo y con log de aviso (sin cuerpo ni cabecera). Cuerpo que no es de WhatsApp → `400`.
- Texto libre con la ventana cerrada: el servidor lo rechaza con `422 reply_window_closed` antes de guardarlo (la interfaz ya no lo ofrece, pero otra pestaña puede estar desactualizada).
- Meta responde que la ventana está cerrada (`131047`) aunque omni la creía abierta (relojes, mensajes no recibidos): fallo permanente con ese código; el mensaje queda `failed` y la interfaz ofrece enviar una plantilla.
- Token caducado o revocado (`190`): fallo permanente del envío, la conexión pasa a credenciales inválidas (`credentials_state = invalid`) y la pestaña Conexión pide pegar un token nuevo (`PUT …/credentials`, que conserva la URL del webhook). Los siguientes envíos fallan rápido sin llamar a Meta hasta que se actualiza el token.
- Límite de Meta (`130429`, `131056`, `80007`) o error 5xx / de red **antes** de enviar la petición: se reintenta con espera creciente (River).
- Tiempo agotado **después** de enviar la petición (no se sabe si Meta lo aceptó): el mensaje pasa a `unknown` y **no** se reintenta solo, porque Meta no ofrece clave de idempotencia y un reintento podría duplicarlo. El agente puede reintentarlo a mano (0012).
- Estado de un `wamid` que omni aún no tiene marcado como enviado (el webhook llega antes de que el job guarde el `wamid`): el job de proceso se reprograma y lo reintenta durante 10 minutos; después se descarta con métrica.
- Plantilla que Meta ya no tiene aprobada (`132001`, `132015`…): fallo permanente con el código; el selector vuelve a cargar el catálogo.

## 5. Reglas de negocio e invariantes
### 5.1 Conexión y webhook
- `phone_number_id` es el `external_id` de la conexión: único entre conexiones activas de toda la plataforma (decisión de la 0000 §14).
- Una conexión = una app de Meta = un número (§14). Un evento cuyo `metadata.phone_number_id` no coincide con el de la conexión se ignora y se cuenta (`whatsapp_foreign_events_total`); nunca se busca otra conexión con ese id.
- Campos: `config.phone_number_id`, `config.business_account_id`, `credentials.access_token`, `credentials.app_secret`. El token de verificación es el mismo token aleatorio de la URL del webhook: Meta ya lo conoce por la URL, así que un segundo secreto no añade protección y se ahorra un campo que mantener sincronizado. Los secretos nunca vuelven en la API: la pestaña Conexión muestra solo el token de verificación (no es un secreto de Meta) y si el App Secret está configurado.
- El App Secret es obligatorio: sin él no se crea la bandeja y ningún `POST` se acepta sin firma (Chatwoot sí los acepta mientras falta).
- Un webhook de Meta puede traer hasta 1000 eventos: se recorren **todas** las `entry`, `changes`, `messages` y `statuses`, un recibo por evento. Los cambios con un `field` distinto de `messages` se responden `200` y se cuentan (`whatsapp_webhook_events_total{kind="ignored"}`).
- Versión de la Graph API: `WHATSAPP_GRAPH_API_VERSION`, una sola para toda la instalación. Se fijó `v24.0` (valor por defecto y de `.env.example`), anotada en la matriz de capacidades. `WHATSAPP_GRAPH_BASE_URL` apunta a otro servidor solo para pruebas (el Meta falso de §11).

### 5.2 Ventana de atención
- La ventana pertenece a la **identidad** del contacto en la conexión (cliente + número), no a la conversación: `contact_identities.last_inbound_at` se actualiza con `GREATEST` en cada mensaje entrante (monótono aunque lleguen desordenados).
- `last_inbound_at` usa la hora del mensaje que da Meta (`timestamp`), no la de llegada: es la estimación conservadora (la ventana nunca parece abierta más tiempo del real).
- Abierta si `now < last_inbound_at + 24 h`. La API devuelve `reply_window: {state: open|closed|none, closes_at}` en la conversación; `none` para proveedores sin ventana (simulador). La regla se decide en el dominio con la capacidad del proveedor, no con `if provider == "whatsapp"` en el núcleo (ADR-0007).

### 5.3 Entrantes
- `EventID`: el `wamid` para mensajes; `wamid:<status>` para estados (cada estado es un evento distinto). `ContactName`: `contacts[].profile.name`.
- `ContactRef`: el BSUID (`contacts[].user_id` o `messages[].from_user_id`) cuando Meta lo manda; si no, el `wa_id`. Desde 2026 Meta omite el teléfono de los clientes con nombre de usuario, así que el BSUID es el único identificador que siempre llega. El `wa_id`, si llega, se guarda como teléfono del contacto. Nunca se «normaliza» el número (p. ej. el `9` de los móviles argentinos): se responde al identificador exacto recibido.
- Texto de los tipos sin soporte completo (traducido con i18n en la interfaz, guardado como tipo + pie):
  `image` → «Imagen» + pie, `video` → «Vídeo» + pie, `audio` → «Audio», `document` → «Documento: <nombre>» + pie, `sticker` → «Sticker», `location` → «Ubicación: <nombre o coordenadas>», `contacts` → «Contacto compartido», `button`/`interactive` → el texto del botón o de la opción elegida, `unsupported` → «Mensaje no compatible».
- Un evento posterior con el **mismo `wamid`** que un mensaje guardado como `unsupported` lo **reemplaza** (caso de Chatwoot #16680); cualquier otro repetido no cambia nada. Para que el segundo evento no lo descarte el recibo de la 0010, el `EventID` de un `unsupported` es `wamid:unsupported`.
- `reaction` y `system` se reciben y se descartan con métrica (reacciones, otra spec).

### 5.4 Salientes y estados
- Texto: 1–4096 caracteres (límite de Meta), comprobado antes de guardar.
- El destinatario es el `ContactRef` de la identidad: un BSUID va en `recipient` y un `wa_id` en `to` (Meta acepta un BSUID en `to` y descarta el mensaje en silencio). `DeliveryRequest` (0012) gana `ContactRef`, que resuelve bootstrap con el paquete raíz de contacts; el envío se enruta al adaptador por `provider` (un `Deliverer` por proveedor registrado, el simulador incluido).
- Plantilla: nombre, idioma y valores de las variables de cuerpo (`{{1}}`… o con nombre). El mensaje guarda el texto ya rellenado (para mostrarlo) y `template_name`/`template_language`. Una plantilla se puede enviar con la ventana abierta o cerrada.
- Estados monótonos (0012): `sent < delivered < read`. **Cambio:** `failed` se acepta desde `pending`, `unknown` y también después de `sent` (Meta puede informar del fallo tras aceptarlo, p. ej. `131026`), nunca después de `delivered` o `read`.
- De cada estado se guarda la categoría de cobro y si es facturable (`pricing.category`, `pricing.billable`) en el mensaje; el último dato recibido gana.

## 6. Concurrencia e idempotencia
| Qué puede pasar a la vez o repetirse | Mecanismo |
|---|---|
| Meta reentrega el mismo webhook (reintenta hasta 7 días) | `webhook_receipts UNIQUE (channel_connection_id, provider_event_id)` + `ON CONFLICT DO NOTHING` (0010) |
| El mismo mensaje en dos webhooks distintos | `messages` único por `(tenant_id, channel_connection_id, provider_message_id)`; `unsupported` → reemplazo controlado `ON CONFLICT … DO UPDATE WHERE kind = 'unsupported'` |
| Álbum de N imágenes del primer mensaje del cliente | Índice único parcial de conversación activa (ADR-0029): 1 conversación |
| Estados desordenados (`read` antes de `delivered`) | `UPDATE … WHERE rank < $nuevo` (0012) |
| Estado antes de que el job guarde el `wamid` | El job de proceso se reprograma (`JobSnooze`) hasta 10 min |
| Dos entrantes casi simultáneos actualizan la ventana | `last_inbound_at = GREATEST(last_inbound_at, $t)` |
| Reintento del job de envío | El job solo envía si el mensaje sigue `pending` (`FOR UPDATE` al tomarlo); tiempo agotado tras enviar → `unknown`, sin reintento automático |
| Dos envíos del mismo agente (doble clic) | `client_message_id` (0012) |
| Un token rechazado por varios envíos a la vez | `UPDATE channel_connections SET credentials_state = 'invalid' … WHERE credentials_state = 'ok'`: un solo cambio y un solo evento |
| Cambiar el token mientras un envío lo rechaza | `PUT …/credentials` escribe credenciales nuevas y `credentials_state = 'ok'` en la misma sentencia; el `UPDATE` del envío lleva `AND credentials_version = $leída`, así que un rechazo del token viejo no invalida el nuevo |

Ninguna llamada a Meta ocurre dentro de una transacción: verificación de credenciales, envío y catálogo de plantillas van fuera.

## 7. Contratos
**API (OpenAPI)**
| Operación | Detalle |
|---|---|
| `GET /webhooks/whatsapp/{token}` | Verificación de Meta. `hub.verify_token` correcto → `200 text/plain` con `hub.challenge`; si no → `403`. Rate limit por conexión (0010). |
| `POST /webhooks/whatsapp/{token}` | `X-Hub-Signature-256: sha256=<hex>` con HMAC-SHA256 del cuerpo crudo y el App Secret. `200`, `400`, `401`, `404` (token desconocido), `429`. |
| `POST /api/v1/inboxes` con `provider: "whatsapp"` | Campos de §5.1. `422 credentials_rejected`, `422 phone_not_in_business_account`, `422 credentials_missing_permission`, `409 connection_in_use`, `503 provider_unavailable` (0008). |
| `GET /api/v1/inboxes/{id}/templates?cursor=` | Plantillas **aprobadas** del `business_account_id`, paginadas (nombre, idioma, categoría, texto del cuerpo, variables). Caché de 5 min en Valkey por conexión (no es estado de negocio). Miembro del inbox. `404` si el inbox no es de la empresa; `409 capability_unsupported` si el proveedor no tiene plantillas. |
| `POST /api/v1/conversations/{id}/messages` | + `kind: "template"` con `template: {name, language, variables}`. `422 reply_window_closed` (texto con la ventana cerrada), `422 template_not_found`, `422 template_variables` (faltan o sobran), `422 invalid_message` (texto más largo de lo que admite el canal), `422 capability_unsupported` (plantilla en un canal sin plantillas), `409 credentials_invalid` (el proveedor rechazó las credenciales), `409 not_connected` (bandeja desconectada). |
| `Conversation` (schema) | + `reply_window: {state, closes_at}` y `channel: {templates, max_text_length}` (qué puede enviar el canal, para que el composer ofrezca solo eso; sale de las capacidades del proveedor). Solo en `GET /conversations/{id}`. |
| `Message` (schema) | + `content_type` (`text`, `image`, `audio`, `video`, `document`, `sticker`, `location`, `contacts`, `unsupported`, `template`), `failure_code` ya existente con los códigos de Meta. |
| `PUT /api/v1/inboxes/{id}/credentials` | Nuevo, genérico para cualquier proveedor: `{credentials}` sustituye las credenciales de una conexión **activa** tras verificarlas con el proveedor (fuera de la transacción), sin cambiar el token del webhook. Pide **todos** los campos secretos del proveedor (en WhatsApp, token y App Secret), porque se verifican y cifran juntos. `422 credentials_rejected`, `422 external_id_mismatch` (el token es de otro número), `409 inbox_archived`, `503 provider_unavailable`. `inboxes.manage`. |
| `Connection` (schema) | + `credentials_state` (`ok`\|`invalid`), `verify_token` (solo `inboxes.manage`); el número visible y el nombre verificado van en `config` (`display_phone_number`, `verified_name`). `Provider` gana `capabilities` (`reply_window_hours`, `templates`, `webhook_verification`, `max_text_length`). La salud de webhooks de la 0017 no cambia. |

**Eventos realtime:** los de la 0012 y 0013 (`message.created`, `message.updated`, `conversation.updated`) y `inbox.updated` cuando cambia la salud de la conexión. Solo ids, sin contenido.

## 8. Datos
- `contact_identities.last_inbound_at timestamptz NULL` (migración nueva).
- `messages`: `content_type text NOT NULL DEFAULT 'text' CHECK (…)`, `template_name text NULL`, `template_language text NULL`, `pricing_category text NULL`, `billable boolean NULL`.
- `channel_connections`: `credentials_state text NOT NULL DEFAULT 'ok' CHECK (IN ('ok','invalid'))`, `credentials_state_at timestamptz NULL` y `credentials_version integer NOT NULL DEFAULT 1` (sube con cada cambio de credenciales; ver §6). La salud de la 0017 se sigue calculando de los recibos.
- Sin tablas nuevas: el catálogo de plantillas se lee de Meta con caché (Meta es la fuente de verdad y se aprueban allí).

| Concepto | Chatwoot | omni | Por qué cambia |
|---|---|---|---|
| Deduplicación de entrantes | `source_id` no único + lock Redis de 24 h | Recibo y mensaje únicos en PostgreSQL | Un lock que caduca convierte un duplicado en una pérdida |
| `unsupported` seguido del mensaje real (#16680) | Se descarta el segundo | Se reemplaza el placeholder | El cliente ve lo que escribió |
| Estado de entrega (#14529) | Se sobrescribe | Monótono por rango | No vuelve atrás con webhooks desordenados |
| Plantillas (#16451) | Campo del inbox, entero, en cada cambio de conversación | Recurso paginado bajo demanda | No bloquea la interfaz con catálogos grandes |
| Ventana de 24 h | Por conversación, con el último entrante; se comprueba al enviar, con el mensaje ya guardado | Dato de la identidad, decidido antes de guardar | El agente no ve un mensaje que luego falla, y otra conversación del mismo cliente no la cierra |
| Lotes de Meta | Solo el primer mensaje o estado del webhook | Todos los eventos del lote | Los demás se perdían sin rastro |
| Estado de un `wamid` desconocido | Se descarta | Se reprograma hasta 10 min | El mensaje no se queda en «enviado» |
| Errores de envío | Sin clasificar, sin reintentos | Por código: reintento, permanente o `unknown` | Un `429` pasajero no es un fallo definitivo |
| Token caducado | Solo se detecta al descargar media; marca en Redis | `credentials_state` en PostgreSQL con cualquier `190` | El administrador se entera al primer envío |
| Webhook sin App Secret | Se acepta sin firma | Se rechaza | Nadie puede inyectar mensajes |

## 9. UX
- **Nueva bandeja → WhatsApp:** formulario con los 4 campos, ayuda de dónde sacar cada uno en Meta y enlace a la guía. Al guardar se abre la pestaña Conexión.
- **Pestaña Conexión:** número visible y nombre verificado, URL del webhook y token de verificación con botón copiar, salud (0017) y botón «Probar conexión» (vuelve a llamar a Meta). Con credenciales inválidas, aviso arriba: «Meta rechazó el token. Pega uno nuevo para volver a enviar.» y el campo para actualizarlo.
- **Composer:** con la ventana abierta, una pastilla discreta «Ventana abierta · cierra a las 18:40». Con la ventana cerrada, el texto libre se desactiva con el motivo y aparece el botón «Enviar plantilla». Notas internas siempre disponibles.
- **Selector de plantillas** (diálogo): búsqueda por nombre, lista paginada, vista previa con las variables resaltadas, un campo por variable, enviar con `Ctrl/Cmd+Enter`. Estados de carga, vacío («Esta cuenta no tiene plantillas aprobadas» + enlace a WhatsApp Manager) y error.
- **Mensaje:** los tipos sin soporte completo se muestran como una tarjeta con icono y el pie de foto; el estado de entrega con los checks de la 0015 y, si falla, el motivo en lenguaje claro (`131047` → «Pasaron más de 24 h: envía una plantilla»).
- Todo en es/en; sin textos fijos.

## 10. Observabilidad y auditoría
- Métricas: `whatsapp_webhook_events_total{kind}`, `whatsapp_foreign_events_total`, `whatsapp_send_total{outcome}`, `whatsapp_send_duration_seconds`, `whatsapp_status_snoozed_total`, `whatsapp_api_errors_total{code}`.
- Logs: tenant, conexión, `wamid` y código de error de Meta. **Nunca** texto de mensajes, teléfonos, nombres, tokens, App Secret, firmas ni cuerpos.
- Auditoría: alta de la conexión, cambio de token, cambio de salud.

## 11. Tests
- **Unitarios:** lote con varios mensajes y estados → un evento por cada uno; mensaje con BSUID y sin `wa_id`; destinatario BSUID → `recipient`, teléfono → `to`; parseo de cada tipo de webhook con fixtures saneados en `channels/whatsapp/testdata/` (sin datos reales); firma válida, inválida y con cuerpo alterado en un byte; handshake con token bueno y malo; mapa de errores de Meta → reintento / permanente / `unknown`; reglas de la ventana; variables de plantilla.
- **Integración (Testcontainers + servidor HTTP falso de Meta):** alta con verificación; entrante → conversación → respuesta → estados; texto con ventana cerrada → `422`; plantilla con ventana cerrada → enviada; `190` → `credentials_state = invalid` una sola vez con 5 envíos a la vez; cambio de token durante un rechazo → queda `ok`; `unsupported` + mensaje real con el mismo `wamid` → reemplazo.
- **Concurrencia:** mismo webhook ×10 en paralelo → 1 mensaje, 1 evento realtime; álbum de 5 imágenes del primer mensaje → 1 conversación; `read` antes que `delivered` → queda `read`; estado antes del `wamid` → se aplica tras el reprogramado.
- **Aislamiento de tenant** (`tests/isolation`): `GET /inboxes/{id}/templates` de otra empresa → `404`; un webhook con el token de la conexión A y el `phone_number_id` de B no crea nada en B; la conexión de otra empresa no aparece en salud ni en plantillas. Se declaran las operaciones nuevas en el registro de la suite.
- **Meta falso:** `cmd/fakemeta` (`make whatsapp-fake`) sirve en `127.0.0.1:9099` el mismo servidor falso de los tests de integración, con un número, tres plantillas y endpoints de control (`/_fake/inbound`, `/_fake/token`, `/_fake/sent`). Sirve para probar en local sin cuenta de Meta y lo usa el E2E en CI.
- **E2E (Playwright, con Meta falso):** crear bandeja WhatsApp, ver la URL del webhook y el token de verificación, recibir un mensaje, contestar, enviar una plantilla, token rechazado → aviso → token nuevo sin cambiar la URL. El cierre de la ventana por reloj queda en los tests de integración y del composer (en el navegador no se puede adelantar el reloj del servidor).

## 12. Criterios de aceptación
- [ ] Dado un token y un App Secret válidos, cuando un administrador crea la bandeja, entonces la conexión queda verificada y la pestaña Conexión muestra la URL y el token de verificación.
- [ ] Dado el handshake de Meta con el token de verificación correcto, entonces omni responde `200` con el `challenge`; con otro token, `403`.
- [ ] Dado un `POST` con la firma alterada, entonces `401` y ningún recibo.
- [ ] Dado el mismo webhook 10 veces en paralelo, entonces hay 1 mensaje y 1 evento realtime.
- [ ] Dado un mensaje del cliente, cuando el agente contesta, entonces Meta recibe un `type=text` y el estado avanza a «leído» aunque los webhooks lleguen desordenados.
- [ ] Dado que pasaron 24 h desde el último mensaje del cliente, entonces el texto libre devuelve `422 reply_window_closed` y una plantilla aprobada sí se envía.
- [ ] Dado un token revocado, entonces el primer envío queda `failed` con `190`, la conexión pasa a `credentials_state = invalid` una vez y la interfaz lo avisa; al pegar un token válido vuelve a `ok` y la URL del webhook no cambia.
- [ ] Dado un tiempo agotado después de enviar a Meta, entonces el mensaje queda `unknown` y no se envía dos veces.
- [ ] Ningún log contiene texto de mensajes, teléfonos, tokens ni cuerpos de webhook.
- [ ] La guía `docs/guides/channels/WHATSAPP_CLOUD_API.md` lleva de cero a un mensaje real en la bandeja con el número de prueba de Meta.

## 13. Rollout
- El proveedor se registra solo con `WHATSAPP_ENABLED=true` (ya en `.env.example`). Apagado, no aparece al crear bandejas y su webhook responde `404`.
- Migraciones solo aditivas (columnas nulas o con valor por defecto).
- Se actualizan `docs/channels/CAPABILITIES.md` (columna whatsapp, versión de API y fecha) y la guía del canal con el runbook de errores típicos.

## 14. Clarificaciones
- **2026-12-14 (Diego):** se aprueban las 5 recomendaciones de §15:
  1. Adjuntos como tarjeta con texto; spec de adjuntos justo después de Telegram.
  2. Solo plantillas ya aprobadas y solo variables de cuerpo.
  3. Una app de Meta por bandeja en la beta; *Embedded Signup* en Fase 5.
  4. Sin doble check azul por ahora; más adelante, ajuste de la bandeja apagado por defecto.
  5. Respuestas citadas y reacciones en una spec de mensajería enriquecida para todos los canales.
- **2026-12-14 (Diego):** antes de cada spec se analiza cómo lo hace Chatwoot. De ese análisis ([chatwoot-whatsapp](../../docs/research/chatwoot-whatsapp.md)) salen estos cambios: recorrer el lote completo (§5.1), App Secret obligatorio (§5.1), comprobaciones de alta de WABA y permisos (§4), BSUID como `ContactRef` con envío por `recipient` (§5.3, §5.4), ventana con la hora de Meta (§5.2) y la tabla de diferencias de §8.

- **2026-12-14 (implementación):** el token de verificación es el de la URL (§5.1); `EventID` propio para `unsupported` (§5.3); `channel` en la conversación y `capabilities` en el proveedor (§7); cambiar credenciales pide todos los secretos (§7); Meta falso para local y E2E (§11).

## 15. Preguntas abiertas
Ninguna. Las cinco se resolvieron el 2026-12-14 (§14).
