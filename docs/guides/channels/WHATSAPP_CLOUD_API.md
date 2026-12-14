# WhatsApp Cloud API (Meta): configuración paso a paso

> Estado en omni: implementado en la [spec 0020](../../../specs/0020-whatsapp-cloud-api/spec.md) y desactivado por defecto (`WHATSAPP_ENABLED=false`). Para probarlo sin cuenta de Meta usa el [Paso 0](#paso-0--probar-sin-cuenta-de-meta-meta-falso); con el número de prueba de Meta, los pasos 1 a 3.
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

## Paso 0 · Probar sin cuenta de Meta (Meta falso)

`make whatsapp-fake` levanta en `127.0.0.1:9099` un servidor que imita la Graph API de Meta: un número (`+1 555 010 0001`, «Omni Dev»), tres plantillas aprobadas (`hello_world`, `order_ready` con `{{1}}` y `{{2}}`, `appointment_reminder` con variables con nombre) y webhooks firmados como los de Meta. Es el mismo servidor de los tests de integración y del E2E de CI. Solo para desarrollo: en producción la configuración rechaza una Graph URL sin https.

1. En `.env`:
   ```bash
   WHATSAPP_ENABLED=true
   WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099
   ```
2. Terminal 1: `make whatsapp-fake` (imprime los valores para la bandeja). Terminal 2: `make dev`.
3. En omni (http://localhost:5173): **Ajustes → Bandejas → Nueva → WhatsApp** con estos valores:

   | Campo | Valor |
   |---|---|
   | Identificador del número de teléfono | `100000000000001` |
   | Identificador de la cuenta de WhatsApp Business | `200000000000001` |
   | Token de acceso | `EAAdevfakemetaaccesstoken0001` |
   | Clave secreta de la app | `devfakemetaappsecret0001` |

   En el paso de miembros marca tu usuario: solo los miembros de la bandeja pueden tomar sus conversaciones. Un token distinto devuelve «Meta rechazó las credenciales», como con Meta real.
4. En la pestaña **Conexión** copia la URL del webhook y el token de verificación. Comprueba el handshake que haría Meta (responde `4242`) y registra la URL en el Meta falso:
   ```bash
   curl "<URL del webhook>?hub.mode=subscribe&hub.verify_token=<token de verificación>&hub.challenge=4242"
   curl -X POST localhost:9099/_fake/webhook -d '{"url":"<URL del webhook>"}'
   ```
5. Un cliente escribe:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","text":"Hola, ¿tienen stock?"}'
   ```
   La conversación aparece en la bandeja con la pastilla «Ventana abierta». Tómala y contesta: el mensaje pasa a entregado y a leído (el falso manda los dos estados, un segundo entre ellos). `curl localhost:9099/_fake/sent` lista lo que omni envió.
6. **Plantilla**: botón «Plantilla» del composer → `order_ready` → rellena las dos variables → «Enviar plantilla».
7. **Token caducado**: `curl -X POST localhost:9099/_fake/token -d '{"ok":false}'` y envía un mensaje: queda «No se pudo entregar» y la bandeja muestra «Token inválido». Para «renovarlo»: `curl -X POST localhost:9099/_fake/token -d '{"token":"EAAdevfakemetaaccesstoken0002","ok":true}'` y en **Conexión → Actualizar credenciales** pega ese token y la misma clave secreta. La URL del webhook no cambia y el siguiente envío llega.

Otros tipos de entrante: `/_fake/inbound` acepta `"type":"image"` (o `audio`, `video`, `document`, `sticker`) y `"caption"`. Al reiniciar el Meta falso se pierde su estado (webhook registrado y token); vuelve a hacer el paso 4.

## Paso 1 · Cuentas y app (15 min)

Menús verificados el 2026-12-14 en [Get started](https://developers.facebook.com/documentation/business-messaging/whatsapp/get-started); Meta los cambia a menudo.

1. Entra en https://developers.facebook.com con tu cuenta de Facebook y regístrate como desarrollador (pide verificar teléfono o tarjeta).
2. **My Apps → Create App**. Escribe un nombre y un email, elige el caso de uso **Connect with customers through WhatsApp** → *Next*. Elige o crea un **Business portfolio**, revisa los requisitos y pulsa **Create app**.
3. Meta te lleva a **Customize use case → Connect on WhatsApp → Quickstart**. Pulsa **Start using the API**: se abre **API Setup**.
4. En *API Setup*, conecta una cuenta de mensajería: elige una existente o **Create a WhatsApp Business account**. Meta asigna un **número de prueba**.

## Paso 2 · Primer mensaje con el número de prueba (10 min, gratis)

En *API Setup*:
1. Pulsa **Generate access token** (token temporal: caduca en unas 24 h; para algo estable, el Paso 5.1).
2. **From**: deja el número de prueba. **To**: añade tu móvil y confirma el código que te llega por WhatsApp (pocos destinatarios de prueba, el panel indica el máximo).
3. Pulsa **Send message**: te llega la plantilla «Hello World».
   Si Meta responde `131030` (destinatario no permitido) con un móvil de Argentina, prueba a registrarlo y enviarlo con y sin el `9` después del `54`. Otros usuarios lo informan así y Chatwoot tiene una regla para esa variante, pero la documentación de Meta no lo confirma ([análisis](../../research/chatwoot-whatsapp.md#5-preguntas-abiertas)).
4. **Responde desde tu móvil** cualquier cosa: eso abre la ventana de 24 h.
5. Copia a tu `.env` (solo para los scripts de desarrollo; omni guarda las credenciales de cada bandeja cifradas en la base de datos):
   ```bash
   WHATSAPP_PHONE_NUMBER_ID=...        # "Phone number ID" del número de prueba
   WHATSAPP_BUSINESS_ACCOUNT_ID=...    # "WhatsApp Business Account ID"
   WHATSAPP_ACCESS_TOKEN=...           # el token que generaste
   WHATSAPP_TEST_RECIPIENT=595...      # tu móvil, formato internacional sin "+"
   ```
6. Comprueba desde la terminal: `bash scripts/channels/whatsapp.sh phone`, `make whatsapp-hello` y, con la ventana abierta, `bash scripts/channels/whatsapp.sh text "hola desde omni"`.
7. ⚠️ Versión de la API: `WHATSAPP_GRAPH_API_VERSION`. Usa la que muestren los ejemplos de `curl` del panel.
8. Copia también el **App Secret**: *App settings → Basic → App secret → Show*. omni lo usa para comprobar la firma de cada webhook.

## Paso 3 · Bandeja en omni y webhook (spec 0020)

1. `WHATSAPP_ENABLED=true` en `.env` y `make dev`.
2. `make tunnel` y deja la terminal abierta: te da una URL `https://….trycloudflare.com` hacia el backend. Meta exige HTTPS con certificado válido (no acepta autofirmados): el túnel lo da.
3. En omni: **Ajustes → Bandejas → Nueva → WhatsApp** y pega Phone number ID, WhatsApp Business Account ID, el token y el App Secret. omni los verifica con Meta antes de guardar.
4. En la pestaña **Conexión** de la bandeja copia la **URL del webhook** y el **token de verificación**. La URL empieza por `PUBLIC_BASE_URL`: pon ahí la URL del túnel (sin barra final) y reinicia, y la pestaña ya muestra la URL que Meta necesita. Sin `PUBLIC_BASE_URL` empieza por `APP_PUBLIC_URL` (`http://localhost:5173`), que Meta no acepta: cambia esa parte por la URL del túnel.
5. En Meta: **Use cases → Customize → Configuration** (o *WhatsApp → Configuration*) → *Webhook* → **Edit**: pega la URL en **Callback URL** y el token en **Verify token** → *Verify and save*. Meta llama a la URL con `GET` y omni le devuelve el `challenge`.
6. En *Webhook fields*, suscribe **messages** (mensajes entrantes y estados `sent/delivered/read/failed`).
7. Escribe al número de prueba desde tu móvil: el mensaje aparece en la bandeja. Contesta desde omni y mira los checks de entrega.

Si el envío falla con «Meta rechazó el token» (el temporal del panel caduca en unas 24 h), genera otro en *API Setup* y pégalo en **Conexión → Actualizar credenciales** junto con el App Secret. La URL del webhook no cambia.

Cada POST de Meta trae `X-Hub-Signature-256: sha256=<HMAC del cuerpo crudo con el App Secret>`; omni lo verifica en tiempo constante **antes** de leer el JSON. Meta reintenta durante 7 días si no recibe `200`, y omni descarta los repetidos.

Cada vez que cambie la URL del túnel hay que actualizar la Callback URL en Meta (la parte `/webhooks/whatsapp/<token>` no cambia). Para no hacerlo a diario, más adelante puedes crear un túnel con nombre fijo en Cloudflare (gratis con un dominio propio).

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
