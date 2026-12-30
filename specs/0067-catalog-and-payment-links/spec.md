# 0067 · Catálogo y links de pago

**Estado:** Approved · **Módulo dueño:** catalog (nuevo; con conversations, integrations y webhooks) · **Fecha:** 2026-12-28

## 1. Problema
Quien vende por chat arma el presupuesto a mano: busca el precio en otra planilla, suma, escribe el detalle y pega un link de pago que creó en otro sistema. Después no sabe desde omni si el cliente pagó, y tiene que entrar al panel del proveedor para ver cada cobro.

Es el punto 14 del plan 07 ([ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md)): «Panel con productos, total y envío del resumen o link de pago al chat». Chatwoot no tiene catálogo ni crea links de pago; su integración con Stripe solo muestra suscripciones y facturas ([investigación](../../docs/research/catalog-and-payment-links.md)).

## 2. Objetivos / No objetivos
**Objetivos**
- Un **catálogo** de la empresa: productos con nombre, descripción, código, precio y activo o inactivo, en la moneda de la empresa.
- **Pedidos** en la conversación: elegir productos y cantidades, sumar un envío o un descuento, ver el total.
- **Enviar** el pedido: omni manda un mensaje con el detalle y el total, y, si hay, el link de pago.
- **Link propio**: pegar un link de cualquier proveedor y marcar el pedido como **Pagado** a mano.
- **Mercado Pago y Stripe** (segunda entrega): con la clave de la empresa, omni crea el link de pago y el aviso del proveedor marca el pedido como pagado.
- Ver en la conversación, en la ficha del contacto y por la API en qué estado está cada pedido.

**No objetivos (esta spec)**
- Sincronizar el catálogo con una tienda (Shopify, Tiendanube, WooCommerce) o con el catálogo de Meta.
- Leer los pedidos que el cliente arma dentro de WhatsApp (mensajes `order`) o mandar mensajes de producto de WhatsApp.
- Stock, variantes (talle, color), impuestos por producto, facturación o envíos con seguimiento.
- Varias monedas por empresa, devoluciones y reembolsos desde omni.
- Que la IA arme pedidos o mande links de pago.

## 3. Actores, tenant y permisos
- **Admin** (`catalog.manage`, nuevo): carga, cambia y desactiva productos; elige la moneda; conecta Mercado Pago o Stripe.
- **Admin y supervisor** (`orders.manage`, nuevo): marcan un pedido como pagado o lo cancelan, en cualquier conversación que ven.
- **Agente** (con acceso a la conversación por la spec 0056): arma, cambia y manda pedidos en ella, y cancela los que armó.
- **Proveedor de pago**: avisa por webhook que un pago se acreditó.
- Todo vive por empresa (RLS). Los roles propios de la spec 0056 pueden tener los dos permisos.

## 4. Flujos
### Principal
1. El admin carga productos en **Ajustes → Ventas → Catálogo** (nombre, precio, código, descripción) y elige la moneda de la empresa.
2. En una conversación, el agente abre **Pedido** en el panel lateral, busca productos por nombre o código y elige cantidades. Puede agregar una línea de **Envío** o de **Descuento** con su monto. El total se ve al instante.
3. Elige cómo se cobra: **Sin link**, **Link propio** (pega una dirección `https://`) o, en la segunda entrega, **Mercado Pago** o **Stripe**.
4. **Enviar**: omni manda al cliente un mensaje con una línea por producto, el total y el link, y el pedido queda **Enviado**. El mensaje se ve en el hilo como cualquier otro, con una tarjeta del pedido.
5. Cuando el cliente paga:
   - Con link propio o sin link, un admin o supervisor pulsa **Marcar pagado** (con una nota opcional, como el número de comprobante).
   - Con Mercado Pago o Stripe, el aviso del proveedor lo marca solo.
6. El pedido queda **Pagado**: el hilo muestra el evento «Pedido pagado», la persona asignada recibe una notificación y sale el webhook `order.paid`.

### Alternativos y de fallo
- Producto desactivado o borrado después de armar el pedido: el pedido conserva su nombre y precio de ese momento; no se puede agregar a un pedido nuevo.
- Cambiar un pedido **Enviado**: se puede mientras no esté pagado; vuelve a **Borrador** y el link del proveedor que tenía deja de valer (omni lo vence en el proveedor si este lo permite). Hay que enviarlo otra vez.
- El proveedor falla al crear el link: `502 payment_provider_unavailable` y el pedido sigue en **Borrador**; no se manda nada.
- La conversación no deja enviar (ventana de 24 horas de WhatsApp cerrada, canal caído): el mismo error que una respuesta normal, y el pedido sigue en **Borrador**.
- Aviso del proveedor con firma mala o para un pago que no se acreditó: se ignora con `200` (así no reintenta) y se cuenta en las métricas.
- Aviso repetido: no cambia nada.
- Pedido vencido (el link venció sin pago): queda **Vencido**; se puede volver a enviar con un link nuevo.
- Total en cero o negativo: `422 invalid_total`; un pedido sin líneas: `422 empty_order`.

## 5. Reglas de negocio e invariantes
- Los montos se guardan en la unidad mínima de la moneda (centavos), como enteros. La moneda es una por empresa (ISO 4217, por defecto `ARS`); cambiarla no cambia los pedidos ya armados.
- Un pedido guarda una **copia** de cada línea: nombre, código, precio unitario y cantidad. Cambiar el producto después no cambia el pedido.
- Líneas: hasta 50 por pedido, cantidad de 1 a 9999. Envío y descuento son líneas propias con su monto (el descuento resta).
- Estados: `draft` → `sent` → `paid`; además `cancelled` y `expired`. `paid` y `cancelled` son finales.
- Un pedido pertenece a una conversación y a su contacto. Una conversación puede tener varios.
- El mensaje del pedido pasa por los mismos pasos que una respuesta del agente: datos sensibles (spec 0066), reglas de envío del canal y la cola de entrega.
- Un link propio tiene que ser `https://` y de hasta 2000 caracteres. omni no lo abre.
- Producto: nombre hasta 120, código hasta 60 y único por empresa (si se pone), descripción hasta 1000, precio de 0 a 10^12 centavos. Hasta 5000 productos por empresa.

## 6. Concurrencia e idempotencia
- El pedido lleva `version`: cambiar o enviar con una versión vieja da `409 version_conflict`.
- Enviar bloquea el pedido (`FOR UPDATE`); el mensaje y el cambio a **Enviado** van en la misma transacción. Enviar dos veces el mismo pedido en el mismo estado manda un solo mensaje (`Idempotency-Key` como en los envíos de la spec 0012).
- Marcar pagado a mano y el aviso del proveedor bloquean el pedido; el segundo encuentra `paid` y no hace nada.
- El aviso del proveedor se identifica por su id de pago: guardarlo dos veces no cambia nada (clave única por empresa y proveedor).

## 7. Contratos
- Catálogo (`catalog.manage` para cambiar; cualquiera con sesión para leer):
  - `GET /catalog/products?q=&active=` (paginado), `POST /catalog/products`, `PATCH /catalog/products/{id}` (con `version`), `DELETE /catalog/products/{id}`.
  - `GET /catalog/settings` → `{currency}` y `PUT /catalog/settings`.
- Pedidos (acceso a la conversación):
  - `GET /conversations/{id}/orders`, `POST /conversations/{id}/orders` con `{lines: [{product_id, quantity} | {kind: shipping|discount, label, amount}], payment: {method: none|link|mercadopago|stripe, url}}`.
  - `PATCH /orders/{id}` (con `version`), `POST /orders/{id}/send`, `POST /orders/{id}/cancel`, `POST /orders/{id}/mark-paid` (`orders.manage`) con `{note}`.
  - `GET /contacts/{id}/orders`.
- Segunda entrega: `GET/PUT /catalog/payment-providers` (`catalog.manage`; la clave nunca vuelve en la respuesta) y `POST /webhooks/payments/{provider}/{token}` (público, sin sesión, verificado por firma).
- `Message` gana `order_id` cuando es el mensaje de un pedido.
- Webhooks de salida (spec 0043): `order.sent`, `order.paid`, `order.cancelled`.

## 8. Datos
- `catalog_settings`: una fila por empresa (`currency`, `version`). Sin fila vale `ARS`.
- `products`: `id`, `tenant_id`, `name`, `sku` (único por empresa cuando no es nulo), `description`, `price_minor bigint`, `active`, `version`, `created_at`, `updated_at`, `deleted_at`.
- `orders`: `id`, `tenant_id`, `conversation_id`, `contact_id`, `number` (correlativo por empresa), `status`, `currency`, `total_minor`, `payment_method`, `payment_url`, `provider_ref`, `paid_at`, `paid_by`, `paid_note`, `expires_at`, `created_by`, `version`, fechas.
- `order_lines`: `order_id`, `position`, `kind` (`product|shipping|discount`), `product_id` (nulo si se borró), `name`, `sku`, `unit_minor`, `quantity`, `amount_minor`.
- Segunda entrega: `payment_providers` (proveedor, clave sellada con el keyring, token del webhook) y `payment_events` (proveedor, id del pago, pedido, estado, cuándo).
- Todas con `tenant_id` en sus claves foráneas y RLS.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Catálogo | no existe | productos con precio y código | Armar el presupuesto sin salir del chat |
| Pedido en el chat | no existe | pedido con líneas, total y tarjeta en el hilo | El cliente recibe un detalle claro |
| Stripe | solo leer suscripciones y facturas | crear el link y saber si pagó | Cobrar, no solo mirar |
| Mercado Pago | no existe | link y aviso de pago | Es el más usado en la región |
| Link propio | se pega a mano | pegar el link y marcar pagado | Sirve con cualquier proveedor |

## 9. UX
- **Ajustes → Ventas → Catálogo**: tabla con buscador (nombre, código, precio, activo), **Nuevo producto** en un panel lateral con la grilla de formulario de la spec 0057, y la moneda arriba.
- **Panel de la conversación → Pedidos**: lista de pedidos con número, total y estado; **Nuevo pedido** abre un editor con buscador de productos, líneas con cantidad (+/−), **Agregar envío**, **Agregar descuento**, el total y el método de cobro. **Enviar** muestra antes una vista previa del mensaje.
- **Hilo**: el mensaje del pedido lleva una tarjeta con el número, las líneas, el total, el estado y el link. Los eventos «Pedido enviado», «Pedido pagado» y «Pedido cancelado» aparecen como los demás eventos.
- **Ficha del contacto**: sección **Pedidos** con los de todas sus conversaciones.
- Atajos: `Alt+P` abre **Nuevo pedido** en la conversación abierta.
- Estados: cargando, vacío («Todavía no hay pedidos»), error con **Reintentar**.

## 10. Observabilidad y auditoría
- Métricas: `orders_total{status}`, `order_payment_links_total{provider,result}`, `payment_webhooks_total{provider,result}`.
- Logs: ids, estados y montos; nunca la clave del proveedor ni el cuerpo del aviso.
- Auditoría: `catalog.product_created`, `_updated`, `_deleted`, `catalog.settings_changed`, `orders.marked_paid` (quién y la nota), `orders.cancelled`, y en la segunda entrega `catalog.payment_provider_changed` (sin la clave).

## 11. Tests
- **Unitarios**: total con envío y descuento, límites de líneas y cantidades, montos en centavos, transiciones de estado, link propio válido o no.
- **Integración**: armar un pedido con productos y mandarlo por el simulador; el mensaje lleva el detalle; cambiar el producto no cambia el pedido; marcar pagado; agente sin permiso no puede marcar pagado; enviar dos veces con la misma clave manda un mensaje.
- **Concurrencia**: dos `send` al mismo pedido: un mensaje; marcar pagado dos veces: un evento.
- **Aislamiento**: los endpoints y las tablas nuevas se declaran en `tests/isolation`; un producto o un pedido de otra empresa da `404`.
- **E2E**: cargar un producto, armar un pedido en una conversación del simulador, enviarlo, marcarlo pagado y ver el evento.
- Segunda entrega: proveedores falsos de Mercado Pago y Stripe con avisos firmados; firma mala ignorada; aviso repetido; pago no acreditado.

## 12. Criterios de aceptación
- [ ] Dado un catálogo con dos productos, cuando armo un pedido con 2 del primero y un envío, entonces veo el total correcto y el cliente recibe el detalle.
- [ ] Dado un pedido enviado con link propio, cuando un supervisor lo marca pagado, entonces el hilo muestra «Pedido pagado» y sale `order.paid`.
- [ ] Dado un agente, cuando intenta marcar pagado, entonces recibe `403`.
- [ ] Dado un producto que cambia de precio, entonces los pedidos ya armados conservan el precio anterior.
- [ ] Dado Mercado Pago conectado, cuando envío un pedido, entonces el mensaje lleva el link y el aviso de pago lo marca pagado (segunda entrega).

## 13. Rollout
- Sin feature flag: sin productos, la sección **Pedidos** muestra cómo cargarlos.
- Dos PR: la primera trae el catálogo, los pedidos, el envío, el link propio y marcar pagado; la segunda, Mercado Pago y Stripe con sus avisos.

## 14. Clarificaciones
Decididas por mí el 2026-12-28 con la regla de Diego «Continúa automáticamente» (2026-12-24):
- P: ¿Catálogo propio o sincronizar con una tienda? → R: propio y simple. Sincronizar depende de cada tienda y puede venir después sobre las mismas tablas.
- P: ¿El pedido se manda solo o se pega en el composer? → R: se manda desde omni con un botón, con vista previa antes. Así el pedido y el mensaje quedan atados y su estado es claro.
- P: ¿Una moneda o varias? → R: una por empresa. Varias monedas complican los totales y los informes, y casi nadie las necesita en el chat.
- P: ¿Qué proveedores primero? → R: link propio en la primera entrega (sirve para todos), Mercado Pago y Stripe en la segunda: son los que tienen API de links y avisos firmados en la región.
- P: ¿Quién marca pagado a mano? → R: admins y supervisores (`orders.manage`). Es lo que se confunde con un fraude si lo hace cualquiera.
- P: ¿Atar el pedido al embudo de ventas (spec 0060)? → R: todavía no; un pedido pagado podría ganar la oportunidad más adelante.
- P: ¿Imágenes de producto? → R: no en esta spec. Un link externo a una imagen deja rastrear a quien abre el panel, y subirla pide más trabajo de archivos.
- P: ¿Que la IA mande pedidos? → R: no por ahora: un error de la IA con dinero es caro. Puede leer el catálogo en una spec propia.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- Parte 1 (catálogo, pedidos, link propio y marcar pagado) en `feat/0067-catalog-orders`. Guía: `docs/guides/catalog/README.md`.
- El texto del mensaje lo arma el panel a partir del pedido guardado y la persona lo puede cambiar antes de enviarlo (vista previa editable). El servidor solo controla largo y que no esté vacío. Así el mensaje sale en el idioma y el formato de la persona.
- El pedido guarda `message_id` del mensaje enviado en lugar de sumar una columna `order_id` a `messages`. La tarjeta del pedido dentro del hilo queda para después: el hilo muestra las líneas «Pedido #N enviado / pagado / cancelado» y el pedido se abre desde el panel.
- Los productos se borran de verdad; las líneas guardan su copia y `product_id` queda en `NULL` (FK `ON DELETE SET NULL`).
- La parte 1 no notifica a la persona asignada cuando se marca pagado (lo hace una persona del equipo, que ya lo sabe). Con Mercado Pago y Stripe, en la parte 2, sí.
- La línea del hilo lleva el número del pedido en `fields` y el pedido en `target_id`.
- Enviar la misma versión otra vez devuelve el pedido ya enviado sin mandar nada (`client_message_id` = `order-<id>-<version>`).

- Parte 2 (Mercado Pago y Stripe) en `feat/0067-payment-providers`. Cada empresa conecta su propia cuenta en Ajustes → Catálogo: el token de acceso o la clave secreta y el secreto que firma los avisos se guardan sellados con el keyring (`payment_providers`), se prueban contra el proveedor antes de guardar (`GET /users/me`, `GET /v1/balance`) y nunca vuelven a salir del servidor: el panel ve solo los últimos cuatro caracteres.
- La dirección de avisos es `/webhooks/payments/{proveedor}/{token}`: el token lleva la empresa y un secreto (como los webhooks de canales) y la fila guarda su SHA-256. Mercado Pago la recibe en cada preferencia (`notification_url`); en Stripe se pega a mano en el panel del proveedor, porque Stripe no acepta una dirección por pago.
- El link se crea al enviar, fuera de la transacción, con la clave de idempotencia `order-<id>-<versión>` (`X-Idempotency-Key`, `Idempotency-Key`): dos pestañas que envían a la vez obtienen un solo link y un solo mensaje. Después, en una transacción, el pedido se bloquea, se comprueba la versión, se guarda el link y sale el mensaje. El texto necesita `{{link}}` donde va el link (`no_link_placeholder`).
- `payment_ref` es la referencia de omni que el proveedor repite (`external_reference`, `client_reference_id`) y `payment_link_id` el id del link en el proveedor. Cambiar o cancelar un pedido enviado vence su link en el proveedor, sin esperar la respuesta para el resultado; un aviso de un link viejo se registra como `stale_link` y no cambia nada.
- Aviso de Mercado Pago: se verifica `x-signature` (HMAC-SHA256 de `id:<data.id>;request-id:<x-request-id>;ts:<ts>;`) y después se lee el pago con la clave de la empresa, porque el aviso solo dice qué pago cambió. Aviso de Stripe: `Stripe-Signature` (HMAC-SHA256 de `<t>.<cuerpo>`, como máximo cinco minutos de antigüedad), eventos `checkout.session.completed` y `checkout.session.async_payment_succeeded`.
- Un aviso sin firma válida responde 200 y no cambia nada (se cuenta en `omni.catalog.payment_notices`); un token desconocido, 404. Un pago aprobado por otro monto o moneda queda como `amount_mismatch` y el pedido sigue enviado. Un pago todavía no aprobado no se registra, para que su aviso de aprobado posterior cuente. Cada pago se registra una vez (`payment_events`, único por empresa, proveedor y pago).
- Pagado por el proveedor: `paid_by` vacío, línea «Pedido #N pagado» del sistema y webhook `order.paid`. El aviso a la persona asignada queda para después: por ahora el panel lo ve en vivo por la línea del hilo.
- Servicio falso para tests y pruebas locales: `paymentstest` y `make pay-fake` (`cmd/fakepay`), con `MERCADOPAGO_API_BASE_URL` y `STRIPE_API_BASE_URL`, que no se aceptan en producción. Solo con el falso un link puede ser `http://`.
