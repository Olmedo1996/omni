# Cobrar con Stripe

## Conectar la cuenta

1. En Stripe, **Desarrolladores → Claves de API**: copia la **clave secreta**.
2. En omni, **Ajustes → Ventas → Catálogo → Cobros → Stripe**: pega la clave y, por ahora, deja vacío el secreto de firma.
3. Copia la **Dirección de avisos** que muestra omni. En Stripe, **Desarrolladores → Webhooks → Agregar destino**, pega esa dirección con el evento `checkout.session.completed` y copia el **secreto de firma**.
4. Vuelve a **Cobros → Stripe**, pega el secreto de firma y **Guardar**.

## Probar en local

1. En `.env` pon `STRIPE_API_BASE_URL=http://127.0.0.1:9096`. Arranca `make dev` y `make pay-fake`.
2. Abre `http://127.0.0.1:9096` y copia la clave y el secreto de firma de Stripe.
3. **Cobros → Stripe**: conecta con los dos. Copia la **Dirección de avisos**, pégala en la página del paso 2 en «Stripe» y **Guardar**.
4. Envía un pedido con cobro **Stripe**, abre el link y toca **Pagar**: el pedido queda **Pagado**.
5. En **Cobros**, desmarca **Usar para cobrar pedidos** en Stripe y **Guardar**: los pedidos nuevos ya no ofrecen Stripe.
