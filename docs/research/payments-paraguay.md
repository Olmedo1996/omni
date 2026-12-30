# Cobros en Paraguay: Bancard, Pagopar y dLocal Go

Investigación para la spec [0068](../../specs/0068-paraguay-payment-providers/spec.md), leída el 2026-12-30. Mercado Pago y Stripe (spec 0067) no abren cuentas para empresas con domicilio en Paraguay, así que una empresa paraguaya que usa omni no puede cobrar con ellos. Los tres de esta nota sí trabajan con comercios paraguayos y cobran en guaraníes (PYG, sin decimales).

Chatwoot @v4.21.0 no tiene ninguno de los tres (tampoco crea links de pago con Mercado Pago o Stripe; ver [catalog-and-payment-links.md](catalog-and-payment-links.md)). No hay comportamiento de Chatwoot que copiar: esta nota se basa solo en la documentación de cada proveedor.

## Bancard (vPOS 2.0, «pago ocasional»)

Fuentes: la especificación de Bancard «Integración con eCommerce Bancard Compra Simple v0.3.1» (copia pública en el sitio de la AFD) y bibliotecas abiertas que siguen la versión 1.22 de la misma especificación (`krugerdavid/laravel-bancard`, `RugerTek.AspNetCore.BancardVPos`). Bancard entrega su documentación al comercio cuando firma el contrato; no hay un portal público para desarrolladores.

- **Ambientes:** producción `https://vpos.infonet.com.py`, pruebas `https://vpos.infonet.com.py:8888`. Las claves de prueba solo sirven en el de pruebas.
- **Claves:** una clave pública (32 caracteres) y una privada (40). Se ven en el portal de comercios de Bancard.
- **Crear el pago:** `POST /vpos/api/0.3/single_buy` con `{"public_key", "operation": {"token", "shop_process_id", "amount", "currency", "description", "return_url", "cancel_url"}}`.
  - `shop_process_id`: número entero que elige el comercio, único para su cuenta.
  - `amount`: decimal con punto y dos decimales, también en guaraníes (`"10330.00"`). `currency`: `"PYG"`.
  - `description`: lo que ve el cliente; la versión 1.22 lo limita a 20 caracteres.
  - `token`: `md5(clave_privada + shop_process_id + amount + currency)`.
  - Respuesta: `{"status": "success", "process_id": "…"}` (hasta 20 caracteres).
- **Pantalla de pago:** el cliente paga en un iframe de Bancard que se carga en una página del comercio con `<script src="{ambiente}/checkout/javascript/dist/bancard-checkout-4.0.0.js">` y `Bancard.Checkout.createForm('contenedor', process_id, {})`. Bancard no da un link para mandar por chat: el comercio tiene que servir esa página. La v0.3.1 todavía mencionaba `GET {ambiente}/payment/single_buy?process_id=…`, que las versiones nuevas reemplazan por el iframe.
- **Confirmación:** Bancard hace `POST` con JSON a la **URL de confirmación** que el comercio carga en el portal de Bancard (una sola por comercio, no por pago). El cuerpo es `{"operation": {"token", "shop_process_id", "response", "response_details", "amount", "currency", "authorization_number", "ticket_number", "response_code", "response_description", "extended_response_description", "security_information"}}`.
  - `response` es `S` (aprobado) o `N`; `response_code` `00` es aprobado.
  - Verificación: `token == md5(clave_privada + shop_process_id + "confirm" + amount + currency)`.
  - Respuesta esperada: HTTP 200 con `{"status": "success"}` en menos de 60 segundos (la 1.22 dice 30). Si no, Bancard da la confirmación por vencida; un 200 que no llegó no quiere decir que el pago se rechazó.
- **Consultar:** `POST /vpos/api/0.3/single_buy/confirmations` con `token = md5(clave_privada + shop_process_id + "get_confirmation")`. Devuelve `confirmation` con los mismos campos.
- **Reversar:** `POST /vpos/api/0.3/single_buy/rollback` con `token = md5(clave_privada + shop_process_id + "rollback" + "0.00")`. Solo el mismo día; `PaymentNotFoundError` quiere decir que no se pagó y `TransactionAlreadyConfirmed` que hay que pedir la anulación al área comercial.
- **Certificación:** antes de pasar a producción, Bancard pide en su portal un pago aprobado, una reversa, una confirmación recibida y una consulta.

## Pagopar

Fuentes: artículo oficial de soporte «API integración de medios de pagos» (versión en inglés) y la «Documentación técnica» en PDF de Pagopar; una integración abierta (`devpbeat/bims-shopify`) confirma la versión 2.0 del alta.

- **Claves:** clave pública y clave privada, en Pagopar.com → «Integrar con mi sitio web». El mismo lugar tiene la **URL de respuesta** (avisos) y la **URL de resultado** (adonde vuelve el cliente), una por comercio.
- **Crear el pedido:** `POST https://api.pagopar.com/api/comercios/2.0/iniciar-transaccion` con JSON:
  - `token = sha1(clave_privada + id_pedido_comercio + strval(floatval(monto_total)))`; `public_key`; `monto_total` (entero en guaraníes); `tipo_pedido: "VENTA-COMERCIO"`; `id_pedido_comercio` (único en el ambiente); `fecha_maxima_pago` (`AAAA-MM-DD HH:MM:SS`; después de esa fecha el pedido se cancela); `descripcion_resumen`.
  - `comprador`: `nombre` y `email` obligatorios, `ciudad` (`"1"` si no hay envío por courier), `telefono` (con `+595`), `documento`, `tipo_documento: "CI"`, `ruc`, `razon_social`, `direccion`, `coordenadas`, `direccion_referencia`.
  - `compras_items[]`: `nombre`, `cantidad`, `precio_total`, `ciudad`, `categoria` (el ejemplo oficial usa `"909"`), `public_key`, `id_producto`, `descripcion`, `url_imagen` y datos del vendedor.
  - Respuesta: `{"respuesta": true, "resultado": [{"data": "<hash del pedido, 64 caracteres>", "pedido": "<número de Pagopar>"}]}`; un error es `{"respuesta": false, "resultado": "Token no coincide."}`.
- **Pantalla de pago:** `https://www.pagopar.com/pagos/<hash>`: es un link que se puede mandar por chat.
- **Aviso:** `POST` a la URL de respuesta con `{"respuesta": true, "resultado": [{"pagado", "numero_comprobante_interno", "ultimo_mensaje_error", "forma_pago", "fecha_pago", "monto", "fecha_maxima_pago", "hash_pedido", "numero_pedido", "cancelado", "forma_pago_identificador", "token"}]}`.
  - Verificación obligatoria: `token == sha1(clave_privada + hash_pedido)`.
  - Casos: pagado `pagado: true`; reversado `pagado: false` con `fecha_pago: null`; pendiente (por ejemplo, boca de cobranza) `pagado: false` con `forma_pago_identificador: "3"`.
  - Respuesta: devolver el mismo JSON `resultado` que mandó Pagopar, con HTTP 200. Sin 200, Pagopar repite cada 10 minutos.
  - El aviso no repite `id_pedido_comercio`: el pedido se encuentra por `hash_pedido`.
- **Consultar:** `POST https://api.pagopar.com/api/pedidos/1.1/traer` con `hash_pedido`, `token = sha1(clave_privada + "CONSULTA")` y `token_publico`. Devuelve `pagado`, `cancelado`, `monto`, `forma_pago`, `fecha_pago`.
- **Ambiente de pruebas:** la documentación no da una dirección aparte; el modo de pruebas se maneja en la cuenta de Pagopar. No encontré cómo cancelar un pedido por la API: vence en `fecha_maxima_pago`.

## dLocal Go

Fuentes: documentación de dLocal ([Paraguay](https://docs.dlocal.com/docs/paraguay), [firma](https://docs.dlocal.com/docs/generate-signature), [avisos](https://docs.dlocal.com/docs/receive-notifications)), [cobertura de dLocal Go](https://dlocalgo.com/en/coverage) y la gema abierta `MetaLabs-inc/dlocal_go`. La documentación de la API de dLocal Go (`docs.dlocalgo.com`) no se deja leer por programas, así que los nombres de campos salen de la gema y de integraciones abiertas.

- **Qué producto:** dLocal tiene dos. **dLocal** (la API de pagos para empresas grandes) pide contrato, IPs autorizadas en el ambiente de pruebas y firma HMAC de cada pedido (`V2-HMAC-SHA256`, `X-Login + X-Date + cuerpo`). **dLocal Go** es el de comercios chicos: alta en línea, claves en el panel y cobro local en Paraguay («local and international payments»). Para empresas que usan omni conviene dLocal Go.
- **En Paraguay:** tarjetas Visa, Mastercard y American Express; Infonet, Practipago, Wepa, Zimple, Tigo Money, Billetera Personal, Wally, Giros Claro, transferencia y QR. Moneda PYG sin decimales; mínimo 7.500 PYG para tarjetas y casi todos los medios. Varios medios piden el documento del pagador (CI), que la pantalla de dLocal pide al cliente.
- **Ambientes:** producción `https://api.dlocalgo.com`, pruebas `https://api-sbx.dlocalgo.com`, cada uno con sus claves.
- **Claves:** API key y secret key (en el panel, Integraciones → API Keys). Autenticación: `Authorization: Bearer <api_key>:<secret_key>`.
- **Crear el pago:** `POST /v1/payments` con `amount` (número en la unidad de la moneda), `currency`, `country` (`PY`), `order_id`, `description`, `success_url`, `back_url` y `notification_url` (por pago). Respuesta: `id`, `status`, `redirect_url` (la pantalla de pago, un link que se puede mandar por chat), `order_id`, `amount`, `currency`, `country`.
- **Aviso:** dLocal Go llama a `notification_url` cuando cambia el estado. El aviso no trae una firma que pueda verificar con lo publicado, así que la integración segura es leer el pago con las claves de la empresa: `GET /v1/payments/{id}`, y creer solo esa respuesta. Estados: `PENDING`, `PAID`, `REJECTED`, `CANCELLED`, `EXPIRED`, `REFUNDED`.
- **Vencimiento:** no encontré cómo vencer un pago por la API.
