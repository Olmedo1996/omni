# Cobrar con Pagopar

Pagopar cobra en Paraguay, solo en guaraníes, con tarjetas, billeteras, transferencias y bocas de cobranza. Su link se puede mandar por chat.

## Conectar la cuenta

1. En Pagopar.com, **Integrar con mi sitio web**: copia la **clave pública** y la **clave privada**.
2. En omni, **Ajustes → Ventas → Catálogo → Cobros → Pagopar**: pega la privada y la pública y **Conectar**.
3. Copia la **Dirección de avisos** y pégala en Pagopar, en la misma página, como **URL de respuesta**.

## Qué tener en cuenta

- La moneda de la empresa tiene que ser PYG.
- Pagopar pide el email del cliente. Si el contacto no tiene, omni no envía el pedido y dice que lo agregues en la ficha del contacto.
- El link vence a los 7 días. Pagopar no deja vencerlo antes por su API: si cambias un pedido enviado, omni ignora el pago del link viejo.
- Un pago en boca de cobranza queda pendiente hasta que el cliente paga: el pedido se marca **Pagado** recién con el aviso de pago.

## Probar en local

1. En `.env` pon `PAGOPAR_API_BASE_URL=http://127.0.0.1:9096`. Arranca `make dev` y `make pay-fake`.
2. **Ajustes → Ventas → Catálogo**: moneda PYG.
3. Abre `http://127.0.0.1:9096` y copia las claves de Pagopar.
4. **Cobros → Pagopar**: pega las claves y **Conectar**. Copia la **Dirección de avisos**, pégala en la página del paso 3 en «Pagopar (URL de respuesta)» y **Guardar**.
5. Arma un pedido con cobro **Pagopar** para un contacto sin email: el editor avisa que Pagopar pide el email, y al enviar dice que falta. Agrega un email en la ficha del contacto y envía otra vez.
6. Abre el link y toca **Pagar**: el pedido queda **Pagado**.
