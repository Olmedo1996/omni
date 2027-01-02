# Catálogo y links de pago: Chatwoot, libredesk y otros (para la spec 0067)

Referencias: Chatwoot v4.21.0 (sin leer `enterprise/`) y libredesk (fork pdf3rn). Solo comportamiento y diseño, sin código. Lo de los proveedores de pago sale de su documentación pública.

## Chatwoot

- **No tiene catálogo de productos ni pedidos.** No hay dónde cargar un producto, armar un total ni mandar un resumen al chat.
- Tiene una **integración con Stripe** (Ajustes → Integraciones), que se conecta con OAuth. Es solo para leer: en el panel de la conversación busca al cliente en Stripe por su correo y muestra sus suscripciones (estado, producto, cantidad, período) y sus últimas cinco facturas, con un botón para abrir el panel de Stripe. Si el contacto no tiene correo, no muestra nada; si hay varios clientes con ese correo, deja elegir.
- **No crea links de pago.** Quien cobra por el chat pega a mano un link que armó en Stripe o en Mercado Pago, muchas veces como respuesta guardada.
- Con Twilio sincroniza las plantillas de tipo `catalog` de WhatsApp (las que muestran el catálogo de Meta), pero no lee los pedidos que el cliente arma en WhatsApp: un mensaje de tipo `order` llega como «mensaje no soportado».
- Lo que piden en los issues: mandar un producto con precio desde el chat, saber si el cliente pagó sin salir de la conversación, y que el link de pago no dependa de copiar y pegar.

## libredesk

- No tiene catálogo, pedidos ni pagos. Seguimos su diseño de paneles y formularios (spec 0057).

## Lo que hacen otros (comportamiento general)

- **Catálogo**: lista de productos con nombre, descripción, código (SKU), precio y activo o no. Se busca por nombre o código al armar un pedido.
- **Pedido o presupuesto en el chat**: el agente elige productos y cantidades, ve el total y manda un resumen con el detalle. Algunos dejan un descuento o el costo de envío como líneas aparte.
- **Link de pago**: el sistema le pide al proveedor un link para ese total y lo manda en el mensaje. Cuando el cliente paga, el proveedor avisa por webhook y el pedido queda **Pagado** en la conversación.
- Los dos proveedores más usados en la región:
  - **Mercado Pago** (Checkout Pro): se crea una «preferencia» con los ítems y su precio y devuelve el link de pago. El aviso de pago llega firmado (`x-signature`, HMAC SHA-256) y hay que leer el pago en la API para confirmar su estado. La preferencia puede vencer en la fecha que se elija.
  - **Stripe** (Checkout): se crea una sesión de pago con los ítems y devuelve el link. Vence entre 30 minutos y 24 horas. El aviso llega firmado (`Stripe-Signature`, HMAC SHA-256 del momento y el cuerpo).
- Muchas empresas chicas cobran con un link propio (otro proveedor, una transferencia, un link fijo de su tienda). Para eso alcanza con pegar el link y marcar el pedido como pagado a mano.

## Qué tomamos para omni

- Un **catálogo** propio de la empresa, simple, sin sincronizar con tiendas en esta spec.
- **Pedidos** dentro de la conversación: productos, cantidades, total en la moneda de la empresa, y un mensaje con el resumen que se manda desde omni.
- **Link de pago** en dos pasos: primero un link propio que se pega y el pedido que se marca pagado a mano (sirve con cualquier proveedor), después Mercado Pago y Stripe con su clave, el link creado solo y el aviso de pago que marca el pedido como pagado.
- El aviso del proveedor nunca se cree solo por su cuerpo: se verifica la firma y se lee el pago en la API del proveedor.

## Aviso de pago y vencimiento (spec 0078, 2027-01-02)
- Chatwoot y libredesk no crean links de pago, así que no los vencen ni avisan pagos. Chatwoot avisa a la persona asignada de lo que pasa en sus conversaciones (asignación, mensaje, mención, SLA); seguimos esa idea: el aviso es para quien atiende, no para toda la bandeja.
- Mercado Pago deja cerrar una preferencia y Stripe expirar una sesión de checkout; Bancard, Pagopar y dLocal Go no publican cómo cerrar un link, así que pueden cobrar después de que omni lo dio por vencido. Por eso un pago del último link de un pedido vencido se acepta.
