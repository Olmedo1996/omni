# Cobrar con Bancard (vPOS 2.0)

Bancard cobra con tarjetas de crédito y débito en Paraguay, solo en guaraníes. No da un link para mandar por chat: el cliente paga en un formulario de Bancard dentro de una página. Por eso el link del mensaje abre una página de omni que muestra solo ese formulario.

## Conectar la cuenta

1. Bancard da la **clave pública** y la **clave privada** en su portal de comercios cuando firmas el contrato de vPOS. Primero entrega las de prueba.
2. En omni, **Ajustes → Ventas → Catálogo → Cobros → Bancard**: pega la clave privada y la pública. Con las claves de prueba, marca **Son claves de prueba**. **Conectar**: omni las prueba con Bancard antes de guardarlas.
3. Copia la **Dirección de avisos** y cárgala en el portal de Bancard como **URL de confirmación**. Es una por comercio.
4. Bancard pide una certificación antes de pasar a producción (un pago aprobado, una confirmación recibida y una consulta). Hazla con las claves de prueba; después cambia a las de producción y desmarca **Son claves de prueba**.

## Qué tener en cuenta

- La moneda de la empresa tiene que ser PYG. Con otra moneda, el editor no ofrece Bancard.
- Bancard muestra al cliente los primeros 20 caracteres de la descripción del pedido.
- Bancard no deja vencer un link sin mover dinero. Si cambias un pedido enviado, omni ignora el pago del link viejo: avisa al cliente que use el nuevo.

## Probar en local

1. En `.env` pon `BANCARD_API_BASE_URL=http://127.0.0.1:9096` y deja `PUBLIC_BASE_URL` vacío. Arranca `make dev` y `make pay-fake`.
2. **Ajustes → Ventas → Catálogo**: cambia la moneda a PYG.
3. Abre `http://127.0.0.1:9096` y copia las claves de Bancard.
4. **Cobros → Bancard**: pega la privada y la pública, marca **Son claves de prueba** y **Conectar**. La tarjeta dice **Prueba**.
5. Copia la **Dirección de avisos** y pégala en la página del paso 3, en «Bancard (URL de confirmación)», y **Guardar**.
6. Envía un pedido con cobro **Bancard** por Telegram. El link abre la página de omni con el formulario del Bancard falso. Toca **Pagar**: el pedido queda **Pagado**.
