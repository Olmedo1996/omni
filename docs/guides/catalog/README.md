# Catálogo, pedidos y cobros (spec 0067)

El catálogo guarda los productos que tu equipo vende. Desde una conversación se arma un pedido con esos productos, un envío o un descuento, y omni se lo manda al cliente con el total y un link de pago propio. Cuando ves el pago acreditado, un admin o supervisor lo marca **Pagado**.

## Qué hay

- **Ajustes → Ventas → Catálogo** (`catalog.manage`, administradores): la moneda de la empresa (ARS si no eliges otra) y la tabla de productos con buscador por nombre o código, **Mostrar desactivados** y **Nuevo producto**. Un clic en el nombre abre el panel lateral para cambiarlo, desactivarlo o borrarlo.
- **Panel de la conversación → Pedidos**: los pedidos de esa conversación (abiertos primero) y **Nuevo pedido**, también con `Alt` + `P`.
- **Editor del pedido**: buscador de productos activos, líneas con cantidad (− y +), **Agregar envío**, **Agregar descuento**, el total al instante y el cobro (**Sin link** o **Link propio** con una dirección `https://`). **Guardar borrador** y **Revisar y enviar**, que muestra el mensaje antes de mandarlo para que lo cambies si quieres.
- **Marcar pagado** (con nota opcional, como el número de comprobante) y **Cancelar pedido**.
- **Hilo**: «Enviaste el pedido #3», «Marcaste pagado el pedido #3» y «Cancelaste el pedido #3», como los demás eventos.
- **Ficha del contacto → Pedidos**: los de todas sus conversaciones.
- **Webhooks** (Ajustes → Integraciones): `order.sent`, `order.paid` y `order.cancelled`.
- **Registro de auditoría**: productos creados, cambiados y borrados, la moneda, pedidos marcados pagados y cancelados. La nota del pago no se guarda en el registro.

## Reglas

- El pedido copia el nombre, el código y el precio de cada producto al agregarlo. Cambiar o borrar el producto después no cambia los pedidos hechos.
- Un producto desactivado no entra en pedidos nuevos. Si un borrador tiene uno, hay que quitarlo para guardarlo.
- El total tiene que ser mayor que cero; un descuento resta.
- Enviar dos veces la misma versión del pedido (dos pestañas, doble clic) manda un solo mensaje.
- Cambiar un pedido **Enviado** lo vuelve a **Borrador**: hay que enviarlo otra vez.
- Si la conversación no deja responder (ventana de 24 horas de WhatsApp cerrada, contacto bloqueado), el pedido sigue en **Borrador** y no se manda nada.
- **Marcar pagado** es de administradores y supervisores (`orders.manage`, se puede dar a un rol personalizado). Cancelar es de quien creó el pedido o de quien tiene `orders.manage`. Un pedido pagado o cancelado ya no cambia.
- Cada empresa numera sus pedidos desde 1.

## Probar en local

1. `make dev`, `make telegram-fake` y entra como admin en la empresa demo (guía de Telegram, paso 0, para la bandeja de prueba).
2. **Ajustes → Ventas → Catálogo**: deja ARS y crea «Remera azul» con código `REM-1` y precio `10000`, y «Gorra» con precio `5000,50`. Busca `rem` y ves solo la remera.
3. Manda un mensaje desde el simulador de Telegram para tener una conversación y ábrela.
4. En el panel, **Pedidos → Nuevo pedido** (o `Alt` + `P`): busca «remera», agrégala y súbela a 2 con **+**. **Agregar envío** con `1500`. El total dice $ 21.500,00.
5. Elige **Link propio** y pega `https://pago.example.com/l/abc`. **Revisar y enviar**: el mensaje trae una línea por producto, el envío, el total y el link. **Enviar al cliente**: el simulador lo recibe y el hilo muestra «Enviaste el pedido #1».
6. **Marcar pagado** con la nota `Comprobante 991`: el pedido queda **Pagado** y el hilo lo muestra.
7. Cambia el precio de la remera en el catálogo y abre el pedido #1: conserva $ 10.000,00 por unidad.
8. Arma otro pedido y **Cancelar pedido**: queda **Cancelado**. En la ficha del contacto, **Pedidos** lista los dos.
9. Entra como agente: puede armar y enviar pedidos, pero no ve **Marcar pagado** ni el catálogo en Ajustes.

## Cobrar con Mercado Pago o Stripe (parte 2)

Cada empresa conecta su propia cuenta en **Ajustes → Ventas → Catálogo → Cobros**. Al enviar un pedido con **Mercado Pago** o **Stripe** como cobro, omni crea el link de pago en esa cuenta y lo pone en el mensaje donde dice `{{link}}`. Cuando el cliente paga, el aviso firmado del proveedor marca el pedido **Pagado** solo y el hilo muestra «Llegó el pago del pedido #N».

- **Mercado Pago**: el access token de producción y la clave secreta de Webhooks (Tus integraciones → tu aplicación). omni manda su dirección de avisos en cada pago: no hace falta pegarla.
- **Stripe**: la clave secreta (Desarrolladores → Claves de API) y el secreto de firma del webhook. Pega la **Dirección de avisos** que muestra omni en Stripe → Desarrolladores → Webhooks, con el evento `checkout.session.completed`.
- omni prueba la clave antes de guardarla y nunca la vuelve a mostrar: solo sus últimos cuatro caracteres. Dejar un campo vacío al guardar mantiene la clave guardada.
- Un aviso sin la firma de tu cuenta, de un link viejo o por otro monto no cambia nada. El mismo aviso dos veces marca el pedido una sola vez.
- Cambiar o cancelar un pedido enviado vence su link en el proveedor. Al volver a enviarlo sale un link nuevo.

### Probar los cobros en local, sin cuentas reales

1. En `.env` pon `MERCADOPAGO_API_BASE_URL=http://127.0.0.1:9096` y `STRIPE_API_BASE_URL=http://127.0.0.1:9096`, y deja `PUBLIC_BASE_URL` vacío: los avisos llegan por `http://localhost:5173/webhooks/...`, que el panel pasa al backend. Arranca `make dev` y, en otra terminal, `make pay-fake`.
2. Abre `http://127.0.0.1:9096`: muestra las claves del Mercado Pago y el Stripe de prueba.
3. **Ajustes → Catálogo → Cobros → Mercado Pago**: pega el access token y la clave secreta de webhooks del paso 2 y **Conectar**. Prueba antes con un token cualquiera: dice que el proveedor rechazó la clave.
4. **Stripe**: conecta con su clave y su secreto. Copia la **Dirección de avisos** y pégala en la página del paso 2, en «Dirección de avisos de Stripe», y **Guardar**.
5. En una conversación de Telegram, **Nuevo pedido** con un producto y cobro **Mercado Pago**. **Revisar y enviar**: el mensaje termina en `Pagar: {{link}}`. Si borras `{{link}}`, **Enviar al cliente** se desactiva. Envíalo: el simulador recibe el mensaje con el link del servicio falso.
6. Abre ese link y toca **Pagar**: en el panel el pedido queda **Pagado** y el hilo dice «Llegó el pago del pedido #N».
7. Repite con **Stripe**. Antes de pagar, cambia el pedido (súmale una unidad): vuelve a **Borrador** y el link viejo dice «Este enlace ya no sirve». Envíalo otra vez y paga el link nuevo.
8. En **Cobros**, desmarca **Usar para cobrar pedidos** en Stripe y **Guardar**: los pedidos nuevos ya no ofrecen Stripe.

## Lo que viene

Avisar a la persona asignada cuando llega un pago, y vencer los links de los pedidos que vencen.
