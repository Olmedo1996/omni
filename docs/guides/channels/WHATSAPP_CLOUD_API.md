# WhatsApp Cloud API (Meta): configuración paso a paso

> Estado en omni: desactivado por defecto (`WHATSAPP_ENABLED=false`). Todo está preparado en `.env.example` y `scripts/channels/whatsapp.sh`; el adaptador se implementa en la Fase 3 con `/new-channel whatsapp`.
> Fuente de verdad: https://developers.facebook.com/documentation/business-messaging/whatsapp/ . Meta cambia precios, límites y versiones de la Graph API con frecuencia: **verifica cada punto marcado con ⚠️ el día que implementes**. Consulta de esta guía: 2026-11-30.

## Resumen de costes (lo que preocupa)

- **Desarrollar y probar es gratis**: Meta da un **número de prueba** con el que puedes enviar mensajes a hasta 5 números verificados (el tuyo incluido) sin método de pago.
- La plataforma (Cloud API, alojada por Meta) no cobra por acceso. Desde el 1 de julio de 2025 Meta **cobra por mensaje de plantilla entregado**, según categoría (marketing, utilidad, autenticación) y país del destinatario.
- Según la página oficial de precios, los mensajes **que no son plantilla** (respuestas libres dentro de la ventana de atención de 24 h abierta por el cliente) son gratis, y las plantillas de utilidad dentro de esa ventana también.
- ⚠️ **Conflicto a verificar**: un aviso de Twilio (proveedor oficial de Meta) indica que **desde el 1 de octubre de 2026** Meta cobra también los mensajes de servicio (no plantilla) y las plantillas de utilidad dentro de la ventana. La página de Meta que consultamos no lo reflejaba todavía. Antes de fijar precios del SaaS, mira la tabla vigente en la documentación de Meta (*Pricing* y *Pricing for non-template messages*).
- Consecuencia para el producto: omni debe **guardar la categoría y el coste informado por Meta** de cada mensaje (objeto `pricing` de los webhooks de estado) para poder mostrar costes por tenant/inbox. Esto va en la spec del canal.

## Conceptos

| Concepto | Qué es |
|---|---|
| Business portfolio (Business Manager) | La "empresa" en Meta. Agrupa apps, cuentas de WhatsApp y métodos de pago |
| App de Meta | Tu integración. Da el App ID y el **App Secret** (firma de webhooks) |
| WABA (WhatsApp Business Account) | Cuenta de WhatsApp de la empresa. Tiene plantillas y números. `WHATSAPP_BUSINESS_ACCOUNT_ID` |
| Phone number ID | Id del número emisor en la API (no es el número). `WHATSAPP_PHONE_NUMBER_ID` |
| Ventana de atención (24 h) | Se abre/renueva cada vez que el **cliente** te escribe. Dentro: mensajes libres. Fuera: solo plantillas aprobadas |
| Plantilla (template) | Mensaje pre-aprobado por Meta, con variables. Única forma de escribir primero o fuera de la ventana |
| System user token | Token permanente para producción (el del panel caduca en 24 h) |

## Paso 1 · Cuentas (15 min)

1. Entra en https://developers.facebook.com con tu cuenta de Facebook y regístrate como desarrollador (pide verificar teléfono o tarjeta).
2. **My Apps → Create app**. Caso de uso: *Connect with customers through WhatsApp* (o tipo *Business*). Asóciala a un Business portfolio (si no tienes, el asistente crea uno).
3. En la app, añade el producto **WhatsApp** → *API Setup* (o *Quickstart*). Meta crea automáticamente una WABA de prueba y un **número de prueba**.

## Paso 2 · Primer mensaje con el número de prueba (10 min, gratis)

En *WhatsApp → API Setup*:
1. Copia a tu `.env`:
   ```bash
   WHATSAPP_PHONE_NUMBER_ID=...        # "Phone number ID" del número de prueba
   WHATSAPP_BUSINESS_ACCOUNT_ID=...    # "WhatsApp Business Account ID"
   WHATSAPP_ACCESS_TOKEN=...           # "Temporary access token" (caduca en 24 h)
   WHATSAPP_TEST_RECIPIENT=595...      # tu móvil, formato internacional sin "+"
   ```
2. En **To**, añade tu número y confirma el código que te llega por WhatsApp (máx. 5 destinatarios de prueba).
3. Comprueba: `bash scripts/channels/whatsapp.sh phone`.
4. Envía la plantilla de ejemplo: `make whatsapp-hello` → te llega "Hello World".
5. **Responde desde tu móvil** cualquier cosa: eso abre la ventana de 24 h. Ahora sí funciona texto libre: `bash scripts/channels/whatsapp.sh text "hola desde omni"`.
6. ⚠️ Versión de la API: `WHATSAPP_GRAPH_API_VERSION` (por defecto `v24.0`). Usa la que muestre el panel de *API Setup* en sus ejemplos de `curl`.

## Paso 3 · Webhook (cuando exista el endpoint del backend)

1. `make tunnel` → copia la URL a `PUBLIC_BASE_URL` en `.env`.
2. En la app: *WhatsApp → Configuration → Webhook → Edit*:
   - **Callback URL**: `$PUBLIC_BASE_URL/webhooks/whatsapp`
   - **Verify token**: el valor de `WHATSAPP_WEBHOOK_VERIFY_TOKEN` de tu `.env` (lo genera `make bootstrap`).
3. Meta hace un `GET ?hub.mode=subscribe&hub.verify_token=...&hub.challenge=...`: el backend responde `hub.challenge` si el token coincide.
4. *Webhook fields* → suscribe **messages** (incluye mensajes entrantes y estados `sent/delivered/read/failed`).
5. Copia el **App Secret** (*App settings → Basic*) a `WHATSAPP_APP_SECRET`. Cada POST trae `X-Hub-Signature-256: sha256=<HMAC del cuerpo crudo con el App Secret>`: el backend lo verifica en tiempo constante **antes** de parsear el JSON.

Cada vez que cambie la URL del túnel hay que actualizar la Callback URL. Para no hacerlo a diario, más adelante puedes crear un túnel con nombre fijo en Cloudflare (gratis con un dominio propio).

## Paso 4 · Plantillas

- Se crean en **WhatsApp Manager → Message templates** (o por API). Categorías: **Marketing**, **Utility** (avisos de una transacción o cuenta: "tu pedido salió"), **Authentication** (códigos). Meta revisa y puede recategorizar (y la categoría define el precio).
- Variables `{{1}}`, `{{2}}` o con nombre; idioma por plantilla; ejemplos obligatorios para aprobar.
- Usos en omni: reabrir una conversación fuera de las 24 h, encuestas CSAT, notificaciones. El composer debe saber si la ventana está abierta y, si no, ofrecer solo plantillas.
- Listar estado: `bash scripts/channels/whatsapp.sh templates`.

## Paso 5 · Pasar a producción (cuando haya clientes)

1. **Token permanente**: *Business settings → Users → System users* → crea uno (Admin), asígnale la app y la WABA, *Generate token* con permisos `whatsapp_business_messaging` y `whatsapp_business_management`. Guárdalo cifrado (en omni, en `channel_connections`), nunca en `.env` de producción.
2. **Número real**: *WhatsApp Manager → Phone numbers → Add*. Debe poder recibir SMS o llamada, y no puede estar usándose a la vez en la app normal de WhatsApp (salvo el modo *coexistence* de WhatsApp Business App ⚠️ verificar disponibilidad en tu país). Nombre visible sujeto a revisión.
3. **Método de pago** en WhatsApp Manager para las plantillas facturables.
4. **Verificación de empresa** del Business portfolio: sube los límites de mensajería (número de clientes únicos a los que puedes escribir primero cada 24 h) ⚠️ los límites y escalones cambian; consulta *Messaging limits*.
5. **Modelo SaaS multi-tenant**: para que cada tenant conecte su propia WABA desde omni, Meta ofrece **Embedded Signup** para *Tech Providers*; requiere *App Review* y verificación. Es trabajo de la Fase 5 (ADR pendiente). Hasta entonces: conexión manual pegando Phone number ID + token del tenant.

## Qué debe cumplir el adaptador (resumen para la spec)

| Tema | Regla |
|---|---|
| Verificación | `X-Hub-Signature-256` sobre el cuerpo crudo; handshake GET con verify token |
| Idempotencia | Meta reentrega el mismo evento: `messages[].id` (wamid) como clave única con `ON CONFLICT DO NOTHING` (Chatwoot usa un lock Redis de 24 h; nosotros constraint en PostgreSQL) |
| Estados | `sent → delivered → read` monótonos; `failed` con código de error; pueden llegar desordenados |
| Ventana 24 h | Calcular desde el último mensaje entrante del contacto; bloquear texto libre fuera y ofrecer plantillas |
| Costes | Guardar `pricing.category` / `pricing.billable` de los webhooks de estado |
| Media | Descargar con el media id **fuera** de la transacción (job), guardar en S3; las URLs de Meta caducan |
| Límites | Respetar errores de rate limit/throughput con backoff; no reintentar errores permanentes (p. ej. plantilla rechazada) |
| Logs | Nunca registrar tokens, App Secret, cuerpo de mensajes ni payloads |
