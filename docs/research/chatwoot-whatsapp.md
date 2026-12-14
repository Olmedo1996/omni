# Cómo resuelve Chatwoot el canal WhatsApp Cloud API

> **Para la spec:** [0020 · Canal WhatsApp Cloud API](../../specs/0020-whatsapp-cloud-api/spec.md) · Fecha: **2026-12-14**
> **Versión de referencia:** Chatwoot `v4.20.3` (copia local de solo lectura). No se ha leído `enterprise/`. No se copia código: se describe el comportamiento y se cita `ruta:línea @v4.20.3`.
> **Fuera del alcance de este análisis:** 360dialog, coexistence (ecos de la app de WhatsApp Business), Embedded Signup, campañas, CSAT por plantilla, llamadas y flujos.
> **Documentación de Meta consultada el 2026-12-14:** [Business-scoped user IDs](https://developers.facebook.com/documentation/business-messaging/whatsapp/business-scoped-user-ids/), además de las dos páginas que cita la spec.

## 1. Flujo observable

**Hechos verificados (ruta:línea @v4.20.3)**

1. **Recepción del webhook.** Una sola ruta por número de teléfono. Primero comprueba la firma de Meta (`app/controllers/webhooks/whatsapp_controller.rb:4`). Si el cuerpo solo trae `tracking_events`, responde `200` sin procesarlo (`:14,22-27`). Si no, encola un job con el cuerpo entero y responde `200` (`:16-17`).
2. **Resolución del canal.** El canal sale del **cuerpo**: `display_phone_number` más `phone_number_id` de `metadata` (`whatsapp_controller.rb:42-44,76-86`; `app/jobs/webhooks/whatsapp_events_job.rb:167-182`). Para encontrarlo prueba el número tal cual y luego una versión normalizada por país. Argentina, Brasil y México tienen variantes con o sin un dígito. Solo acepta el candidato cuyo `phone_number_id` coincide (`app/services/whatsapp/webhook_channel_finder_service.rb:12-20,28-34`; `app/services/whatsapp/phone_normalizers/argentina_phone_normalizer.rb:6-11`).
3. **Serialización por remitente.** El job toma un mutex de Redis por (bandeja, remitente) con TTL de 30 s. Si no lo consigue, reintenta 20 veces cada 2 s (`whatsapp_events_job.rb:6,19-26`). Los webhooks de solo estados no toman el lock.
4. **Proceso.** Si el cambio trae `statuses`, procesa **solo el primero** (`app/services/whatsapp/incoming_message_base_service.rb:14,52`). Si trae `messages`, procesa **solo el primero** (`:17,71`). Para ambos lee únicamente `entry[0].changes[0]` (`app/services/whatsapp/incoming_message_whatsapp_cloud_service.rb:7-9`).
5. **Deduplicación de entrantes.** Busca un mensaje con ese `source_id` y, si no existe, toma un lock de Redis `SET NX` de 24 h por `wamid` (`incoming_message_base_service.rb:38-39`; `app/services/whatsapp/message_dedup_lock.rb:7,16-18`). La búsqueda por `source_id` es **global**, sin filtrar por bandeja ni cuenta (`app/services/whatsapp/incoming_message_service_helpers.rb:99-103`).
6. **Conversación.** Reutiliza la última conversación no resuelta del contacto en esa bandeja, o la última a secas si la bandeja tiene «una sola conversación». Si no hay, crea una. Todo va dentro de una transacción junto con el mensaje (`incoming_message_base_service.rb:45-48,108-129`).
7. **Contenido.**
   - El texto sale, en este orden, de `text.body`, `button.text`, el título de la respuesta de botón o lista, o el nombre del contacto compartido (`incoming_message_service_helpers.rb:27-36`).
   - Descarta las reacciones, los mensajes efímeros y `request_welcome` (`:55-57`; `incoming_message_base_service.rb:32`).
   - Un `unsupported` se guarda como mensaje con un texto fijo y una marca (`incoming_message_base_service.rb:84-91`).
   - Los adjuntos se descargan en el mismo job: primero pide la URL a Meta y luego baja el fichero (`incoming_message_whatsapp_cloud_service.rb:11-28`).
8. **Envío.**
   - Un job envía el mensaje. Con plantilla, la manda. Con texto, solo lo manda si la conversación está dentro de la ventana. Si no lo está, el mensaje **ya guardado** pasa a `failed` con un texto de error (`app/services/whatsapp/send_on_whatsapp_service.rb:8-17`).
   - La plantilla se busca en un catálogo guardado en el canal. Si no está, el mensaje falla con «plantilla no encontrada» (`:30-42`).
   - El `wamid` que devuelve Meta se guarda como `source_id` (`:50,54-55`).
9. **Estados.** Busca el mensaje por `wamid`. Si no lo encuentra, **descarta el estado sin rastro** (`incoming_message_base_service.rb:51-59`). Si lo encuentra, aplica el cambio con un lock de fila (`app/services/messages/status_update_service.rb:10-18`).

## 2. Modelo de datos

**Hechos verificados**

- El canal guarda en `provider_config` el `api_key`, `phone_number_id`, `business_account_id` y los tokens del webhook (`whatsapp_controller.rb:29-33,64-74`; `app/services/whatsapp/providers/whatsapp_cloud_service.rb:78-80,120-126`).
- El catálogo de plantillas se guarda entero en `message_templates` del canal. Un planificador lo sincroniza cuando tiene más de 3 h (`app/jobs/channels/whatsapp/templates_sync_scheduler_job.rb:5-12`; `whatsapp_cloud_service.rb:35-62`). Al enviar solo se usan las de estado `APPROVED` (`app/services/whatsapp/template_processor_service.rb:21-25`).
- La necesidad de reautorizar es un contador y una marca en **Redis**. Hacen falta 2 errores de autorización (`app/models/concerns/reauthorizable.rb:16,19-35`). En WhatsApp Cloud solo lo activa un `401` al **descargar media** (`incoming_message_whatsapp_cloud_service.rb:18`).
- El fallo de un envío se guarda en `external_error` como el texto del error de Meta, sin el código (`app/services/whatsapp/providers/base_service.rb:44-55`). El fallo de un estado sí guarda «código: título» (`incoming_message_base_service.rb:61-68`).
- La ventana de 24 h no se guarda. Se calcula por **conversación** con el `created_at` del último mensaje entrante de esa conversación (`app/services/conversations/message_window_service.rb:17-38,67-69`).
- La API usa versiones de la Graph API mezcladas y fijas en el código: `v13.0` para texto, plantillas y media, `v14.0` para la cuenta y `v24.0` para adjuntos (`whatsapp_cloud_service.rb:95-97,120-126,150`).
- El destinatario puede ser un teléfono (`to`) o un *business-scoped user ID* (`recipient`). Chatwoot elige el campo según el formato del identificador (`base_service.rb:57-69`). Para el lock prefiere el BSUID «padre», luego el BSUID y por último el teléfono (`whatsapp_events_job.rb:123-137`).

## 3. Garantías y fallos

**Hechos verificados**

| Punto | Qué hace Chatwoot | Consecuencia |
|---|---|---|
| Lotes de Meta | Solo procesa el primer mensaje o estado de `entry[0].changes[0]` (`incoming_message_base_service.rb:52,71`; `incoming_message_whatsapp_cloud_service.rb:8`) | Meta agrupa hasta 1000 eventos por webhook. El resto se pierde sin rastro |
| Duplicados | Comprobación y después lock de Redis de 24 h, sin índice único (`incoming_message_base_service.rb:38-39`; `message_dedup_lock.rb:7`) | Si Redis se vacía o el lock caduca, vuelve el duplicado. Si el job falla después del lock, el reintento se descarta: se pierde el mensaje |
| Álbumes | Mutex por remitente de 30 s y 20 reintentos (`whatsapp_events_job.rb:6,19-26`) | El propio comentario admite que, si se agota el presupuesto, el mensaje se pierde |
| Estado antes que el `wamid` | Se descarta (`incoming_message_base_service.rb:53`) | El mensaje se queda en «enviado» para siempre |
| Orden de estados | Solo avanza, pero `failed` se acepta desde y hacia cualquier estado (`status_update_service.rb:36-45`) | Un `failed` tardío tapa un `read`, y un `read` puede «revivir» un `failed` |
| Errores de envío | Sin clasificar. Cualquier error pasa a `failed` con el texto de Meta (`base_service.rb:34-55`). El job de envío no declara reintentos (`app/jobs/send_reply_job.rb:1-30`) | Un `429` o un 5xx pasajero es un fallo definitivo. Un tiempo agotado lanza una excepción sin un estado claro |
| Token caducado | Solo se detecta al descargar media, y la marca vive en Redis (`incoming_message_whatsapp_cloud_service.rb:18`; `reauthorizable.rb:19-35`) | Si caduca el token, los envíos fallan uno a uno sin avisar al administrador |
| Ventana | Se mira al **enviar**, con el mensaje ya guardado (`send_on_whatsapp_service.rb:15-17`), y por conversación (`message_window_service.rb:34-38`) | El agente ve su mensaje y luego un fallo. Si el cliente escribió en otra conversación, la ventana parece cerrada aunque Meta la tenga abierta |
| Firma | Si la bandeja aún no tiene App Secret, acepta webhooks sin firma y solo deja un aviso en el log (`whatsapp_controller.rb:52-62`) | Durante ese tiempo cualquiera puede inyectar mensajes |
| Tenant | El canal sale del cuerpo del webhook, y el mensaje para un estado se busca sin filtrar por cuenta (`whatsapp_controller.rb:76-86`; `incoming_message_service_helpers.rb:99-103`) | El aislamiento depende de que el cuerpo sea veraz y de que los `wamid` no coincidan entre cuentas |

**Lo que Chatwoot hace bien y conviene copiar como comportamiento:**

- **Alta manual** (`app/services/whatsapp/manual_setup_validation_service.rb`):
  - Comprueba que el `phone_number_id` pertenece a la WABA indicada (`:39-49`).
  - Comprueba que el número está verificado o conectado en Meta (`:51-55`).
  - Comprueba que el número no está ya en otra bandeja (`:57-63`).
  - Comprueba que el token puede leer plantillas y tiene permiso de mensajería, y da un mensaje distinto para cada fallo (`:65-84`).
- **Destinatario sin teléfono:** usa `recipient` para un BSUID y nunca `to`. Meta acepta el envío con `to` y descarta el mensaje en silencio (`base_service.rb:57-69`).
- **Tipos marcados como `unsupported`:** guarda un mensaje visible en lugar de dejar la conversación vacía (`incoming_message_base_service.rb:81-91`).
- **Salud del número:** consulta en Meta `quality_rating`, el límite de mensajería, `name_status` y `throughput` (`app/services/whatsapp/health_service.rb:103-120`). Trata el código `190` como error de autorización (`:12-14`).

## 4. Qué haremos distinto en omni

| Tema | omni (spec 0020) |
|---|---|
| Lotes | Se recorren **todas** las `entry`, `changes`, `messages` y `statuses`: un recibo por evento (0010) |
| Duplicados y álbumes | Recibo y mensaje únicos en PostgreSQL y conversación activa única (ADR-0029). Sin locks que caduquen |
| Estado antes que el `wamid` | Se reprograma el job hasta 10 min y luego se descarta con métrica |
| Orden de estados | Monótono. `failed` solo se acepta desde `pending`, `unknown` o `sent`. Nunca después de `delivered` o `read`, y nunca vuelve atrás |
| Errores de Meta | Se clasifican por código: se reintenta, es permanente o queda `unknown`. Se guarda el código, no solo el texto |
| Token | `190` en cualquier llamada pone `credentials_state = invalid` en PostgreSQL, con aviso en la pestaña Conexión y actualización sin cambiar la URL |
| Ventana | Se guarda en la **identidad** (cliente + número). Se decide en el servidor **antes** de guardar (`422`). Se usa la hora del mensaje que da Meta, que es la estimación conservadora |
| Tenant | Sale del token de la URL. Un `phone_number_id` distinto en el cuerpo se descarta. Los estados se buscan dentro de la conexión |
| Firma | Siempre obligatoria. Sin App Secret no se crea la bandeja |
| Versión de API | Una sola versión configurable (`WHATSAPP_GRAPH_API_VERSION`) |
| Alta | Se adoptan las comprobaciones de Chatwoot: el número pertenece a la WABA, el token tiene permiso de plantillas y no hay otra bandeja activa con el número. Cada fallo tiene su propio código `422` |
| Destinatario | `ContactRef` es el BSUID (`user_id`) cuando Meta lo manda y, si no, el `wa_id`. Se envía con `recipient` o con `to` según el caso. Se responde siempre al identificador exacto que llegó, sin «normalizar» el teléfono |
| Plantillas | Se leen de Meta por páginas, con caché de 5 min, en lugar de un catálogo entero de hasta 3 h de antigüedad |

## 5. Preguntas abiertas

**Suposiciones (no verificadas en el código)**

- La ventana de 24 h de Meta cuenta desde el último mensaje del cliente a ese número de empresa, no por conversación. Es lo que dice la documentación de Meta sobre la ventana de servicio. La página de BSUID no aclara si cambia algo para los usuarios con nombre de usuario.
- **Números argentinos en la lista de destinatarios del número de prueba:** usuarios de Meta informan del error `131030` («destinatario no permitido») cuando el `wa_id` lleva el `9` después del `54`. La normalización de Chatwoot apunta a la misma rareza. No está verificado en la documentación de Meta.

**Preguntas**

- **Rotación de identidad:** el BSUID cambia si el cliente cambia de teléfono, y Meta lo avisa con un mensaje `system`. En la 0020 se descarta con métrica. Unir las dos identidades queda para una spec de contactos.
- **BSUID padre** (`parent_user_id`, compartido entre carteras de negocio): no se usa en la 0020.
