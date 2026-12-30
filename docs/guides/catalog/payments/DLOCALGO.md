# Cobrar con dLocal Go

dLocal Go es la versión para comercios de dLocal: alta en línea y claves en el panel. En Paraguay cobra con tarjetas, Tigo Money, Billetera Personal, Zimple, Wally, Infonet, Practipago, Wepa, transferencia y QR. También cobra en otras monedas de la región.

## Conectar la cuenta

1. En el panel de dLocal Go, **Integraciones → API Keys**: copia la **API key** y la **secret key**. Las del ambiente de pruebas son otras que las de producción.
2. En omni, **Ajustes → Ventas → Catálogo → Cobros → dLocal Go**: pega la secret key y la API key. Con las de pruebas, marca **Son claves de prueba**. **Conectar**.
3. omni manda su dirección de avisos con cada pago: no hace falta pegarla en dLocal Go.

## Qué tener en cuenta

- Monedas: PYG, ARS, BOB, BRL, CLP, COP, MXN, PEN, UYU, CRC, GTQ y DOP. El país del cobro sale de la moneda de la empresa.
- En Paraguay el mínimo para casi todos los medios es 7.500 guaraníes.
- omni no confía en el aviso: con cada aviso lee el pago en dLocal Go con las claves de la empresa y marca el pedido solo si dLocal Go dice que está pagado.
- dLocal Go no deja vencer un link por su API: si cambias un pedido enviado, omni ignora el pago del link viejo.

## Probar en local

1. En `.env` pon `DLOCALGO_API_BASE_URL=http://127.0.0.1:9096`. Arranca `make dev` y `make pay-fake`.
2. **Ajustes → Ventas → Catálogo**: moneda PYG o ARS.
3. Abre `http://127.0.0.1:9096` y copia las claves de dLocal Go.
4. **Cobros → dLocal Go**: pega las claves, marca **Son claves de prueba** y **Conectar**.
5. Envía un pedido con cobro **dLocal Go**, abre el link y toca **Pagar**: el pedido queda **Pagado**.
6. Cambia la moneda a USD: el editor ya no ofrece dLocal Go y dice por qué.
