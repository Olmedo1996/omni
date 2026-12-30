# Cobrar con Mercado Pago

## Conectar la cuenta

1. En Mercado Pago, **Tus integraciones → tu aplicación**: copia el **access token** de las credenciales de producción.
2. En la misma aplicación, **Webhooks → Configurar notificaciones**: copia la **clave secreta**.
3. En omni, **Ajustes → Ventas → Catálogo → Cobros → Mercado Pago**: pega las dos y **Conectar**. omni manda su dirección de avisos con cada pago: no hace falta pegarla en Mercado Pago.

## Probar en local

1. En `.env` pon `MERCADOPAGO_API_BASE_URL=http://127.0.0.1:9096`. Arranca `make dev` y, en otra terminal, `make pay-fake`.
2. Abre `http://127.0.0.1:9096` y copia el token y la firma secreta de Mercado Pago.
3. **Cobros → Mercado Pago**: prueba primero con un token cualquiera: dice que el proveedor rechazó las claves. Pega después las del paso 2 y **Conectar**.
4. En una conversación de Telegram (`make telegram-fake`), **Nuevo pedido** con un producto y cobro **Mercado Pago**. **Revisar y enviar**: el mensaje termina en `Pagar: {{link}}`. Si borras `{{link}}`, **Enviar al cliente** se desactiva. Envíalo: el simulador recibe el link del servicio falso.
5. Abre el link y toca **Pagar**: el pedido queda **Pagado** y el hilo dice «Llegó el pago del pedido #N».
6. Arma otro pedido, envíalo y cámbialo antes de pagar (súmale una unidad): vuelve a **Borrador** y el link viejo dice «Este enlace ya no sirve».
