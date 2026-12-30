# Cobros con proveedores de pago (specs 0067 y 0068)

Cada empresa conecta su propia cuenta en **Ajustes → Ventas → Catálogo → Cobros**. Al enviar un pedido con un proveedor como cobro, omni crea el link de pago en esa cuenta y lo pone en el mensaje donde dice `{{link}}`. Cuando el cliente paga, el aviso del proveedor marca el pedido **Pagado** solo y el hilo muestra «Llegó el pago del pedido #N».

| Proveedor | Guía | Monedas | Claves de prueba | Dirección de avisos |
| --- | --- | --- | --- | --- |
| Mercado Pago | [MERCADOPAGO.md](MERCADOPAGO.md) | la de la cuenta | no (usa las de producción) | omni la manda con cada pago |
| Stripe | [STRIPE.md](STRIPE.md) | las de Stripe | no | se pega en Stripe |
| Bancard | [BANCARD.md](BANCARD.md) | solo guaraníes | sí | se pega en el portal de Bancard |
| Pagopar | [PAGOPAR.md](PAGOPAR.md) | solo guaraníes | no | se pega en Pagopar |
| dLocal Go | [DLOCALGO.md](DLOCALGO.md) | PYG, ARS, BOB, BRL, CLP, COP, MXN, PEN, UYU, CRC, GTQ, DOP | sí | omni la manda con cada pago |

## Reglas para todos

- omni prueba las claves antes de guardarlas y nunca las vuelve a mostrar: solo sus últimos cuatro caracteres. Dejar un campo vacío al guardar mantiene la clave guardada.
- **Son claves de prueba** (Bancard y dLocal Go) usa el ambiente de pruebas del proveedor. La tarjeta del proveedor muestra **Prueba** mientras esté marcado.
- El editor del pedido ofrece solo los proveedores conectados que cobran en la moneda de la empresa, y dice cuáles quedaron fuera.
- Un aviso sin la firma de tu cuenta, de un link viejo o por otro monto no cambia nada. El mismo aviso dos veces marca el pedido una sola vez.
- Cambiar o cancelar un pedido enviado vence su link en Mercado Pago y Stripe. Bancard, Pagopar y dLocal Go no dejan vencer un link por su API: omni ignora el pago de un link viejo, y Pagopar lo cancela solo a los 7 días.

## Probar en local, sin cuentas reales

Todos los proveedores tienen un servicio falso en `make pay-fake` (puerto 9096). En `.env` pon la dirección del servicio falso en la variable de cada proveedor que quieras probar, deja `PUBLIC_BASE_URL` vacío (los avisos llegan por `http://localhost:5173/webhooks/...`, que el panel pasa al backend) y arranca `make dev`. Abre `http://127.0.0.1:9096`: muestra las claves de prueba de cada proveedor y guarda las direcciones de avisos que hay que pegar. Cada guía tiene sus pasos.

Las variables `*_API_BASE_URL` no se aceptan en producción.
