# 0068 · Cobros en Paraguay: Bancard, Pagopar y dLocal Go

**Estado:** Approved · **Módulo dueño:** catalog · **Fecha:** 2026-12-30

## 1. Problema
La spec 0067 deja cobrar un pedido con Mercado Pago o Stripe, pero ninguno de los dos abre cuentas para empresas con domicilio en Paraguay. Una empresa paraguaya que usa omni hoy solo puede pegar un link propio y marcar el pedido como pagado a mano.

Diego pidió (2026-12-30) sumar los proveedores que usan los comercios de Paraguay: Bancard, Pagopar y dLocal, con una documentación y una guía por proveedor. La [investigación](../../docs/research/payments-paraguay.md) resume lo que dice cada uno. Chatwoot no tiene ninguno.

## 2. Objetivos / No objetivos
**Objetivos**
- Conectar **Bancard** (vPOS 2.0, pago ocasional), **Pagopar** y **dLocal Go** con la cuenta propia de la empresa, igual que Mercado Pago y Stripe: claves selladas, probadas antes de guardar, dirección de avisos propia.
- Al enviar un pedido, crear el link del proveedor elegido y ponerlo donde va `{{link}}`.
- Marcar el pedido como **Pagado** cuando llega un aviso verificado, con las mismas reglas que la spec 0067 (monto, moneda, link viejo, pedido cerrado, una vez por pago).
- **Modo de prueba** por proveedor donde el proveedor tiene un ambiente aparte (Bancard y dLocal Go).
- Un servidor falso de los tres para probar en local y en los tests, y una guía por proveedor.

**No objetivos (esta spec)**
- La API de dLocal para empresas grandes (contrato, IPs autorizadas): se usa dLocal Go.
- Reversas, reembolsos y cobros con tarjeta guardada (Bancard «catastro», Pagopar recurrente).
- Pagos en cuotas, Zimple por número de teléfono, facturación electrónica de Bancard.
- Elegir la forma de pago dentro de omni (Pagopar `forma_pago`): el cliente elige en la pantalla del proveedor.
- Cobrar en otra moneda que la de la empresa.

## 3. Actores, tenant y permisos
Los mismos de la spec 0067: el admin (`catalog.manage`) conecta los proveedores; el agente envía pedidos; el proveedor avisa por webhook. Todo por empresa con RLS.

## 4. Flujos
### Principal
1. El admin abre **Ajustes → Ventas → Catálogo → Cobros** y conecta un proveedor:
   - **Bancard:** clave pública y clave privada, y si son de pruebas. Copia la **dirección de avisos** de omni en el portal de comercios de Bancard (URL de confirmación).
   - **Pagopar:** clave pública y clave privada. Copia la dirección de avisos en Pagopar.com → «Integrar con mi sitio web» → URL de respuesta.
   - **dLocal Go:** API key y secret key, y si son de pruebas. No hay nada que copiar: omni manda la dirección en cada pago.
2. omni prueba las claves contra el proveedor y las guarda selladas. El panel muestra los últimos cuatro caracteres.
3. En el pedido, el agente elige el proveedor como forma de cobro y lo envía. omni crea el pago y manda el mensaje con el link:
   - **Bancard:** omni crea el pago (`single_buy`) y el link es una página de omni (`/webhooks/payments/bancard/checkout/{process_id}`) que muestra el formulario de Bancard (iframe), porque Bancard no da un link propio.
   - **Pagopar:** el link es `https://www.pagopar.com/pagos/{hash}`.
   - **dLocal Go:** el link es el `redirect_url` del pago.
4. El cliente paga. El proveedor avisa, omni verifica el aviso y marca el pedido como pagado, como en la spec 0067.

### Alternativos y de fallo
- La moneda de la empresa no es una que el proveedor cobra (Bancard y Pagopar: solo PYG; dLocal Go: las de su tabla) → no se puede enviar con ese proveedor (`provider_currency`) y el editor lo avisa antes.
- Pagopar pide el nombre y el correo del cliente. Si el contacto no tiene correo, no se puede enviar con Pagopar (`provider_needs_email`) y el editor lo avisa antes.
- dLocal Go no cobra menos de 7.500 PYG con casi todos los medios: omni deja enviar y dLocal Go decide; el rechazo es `provider_rejected`.
- Aviso de Bancard con un token que no coincide, o de Pagopar con un token que no coincide → responde como siempre y no cambia nada (`bad_signature`).
- Aviso de dLocal Go → omni lee el pago con las claves de la empresa y cree solo esa respuesta.
- Aviso de un pago de otro monto, de un link viejo o de un pedido cerrado → igual que la spec 0067.
- Cambiar o cancelar un pedido enviado no vence el link en estos tres: Bancard solo deja reversar un pago (mueve dinero), y Pagopar y dLocal Go no publican cómo vencer un pago. Un pago tardío queda registrado como link viejo o pedido cerrado.

## 5. Reglas de negocio e invariantes
- Cada link que omni crea queda registrado con su proveedor, su id en el proveedor, el pedido y la referencia (`payment_links`). Así un aviso que solo trae el id del proveedor (Bancard `shop_process_id`, Pagopar `hash_pedido`, dLocal Go `id`) encuentra su pedido aunque el pedido ya tenga otro link.
- Bancard y Pagopar piden un número entero propio por pago (`shop_process_id`, `id_pedido_comercio`), único para la cuenta: omni lo toma de una secuencia de la base, uno nuevo por link.
- Montos en PYG: Bancard `"150000.00"`, Pagopar `150000`, dLocal Go `150000`.
- La descripción que ve el cliente en Bancard se corta a 20 caracteres (`Pedido #12`).
- Pagopar: `fecha_maxima_pago` es el vencimiento del pedido (spec 0067) o, sin vencimiento, 7 días; el comprador lleva nombre, correo y, si hay, teléfono del contacto, y `ciudad` `"1"` (sin envío por courier). Cada línea del pedido va como un ítem con la categoría general del ejemplo oficial (`"909"`). El envío y el descuento van dentro del total: si el pedido tiene descuento, va un solo ítem con el total para que los ítems sumen el monto.
- El aviso se contesta como pide cada proveedor: Bancard `{"status":"success"}`, Pagopar el mismo `resultado` que mandó, dLocal Go y los demás 200 sin cuerpo.
- Solo el modo de prueba de Bancard y dLocal Go cambia la dirección del proveedor. Pagopar maneja las pruebas dentro de su cuenta.

## 6. Concurrencia e idempotencia
- Igual que la spec 0067: el link se crea fuera de la transacción y la versión del pedido decide qué envío gana. Bancard y Pagopar no tienen clave de idempotencia: dos pestañas que envían a la vez pueden crear dos pagos en el proveedor; solo el que gana queda en el pedido y el otro nunca llega al cliente.
- Un aviso repetido no hace nada dos veces (`payment_events`, único por empresa, proveedor y pago).

## 7. Contratos
- `PaymentProvider` y `OrderPayment.method` suman `bancard`, `pagopar` y `dlocalgo`.
- `PaymentProviderInput` suma `test_mode` (boolean). `secret` es la clave privada o secret key; `webhook_secret` es, en estos tres, la clave pública o API key. `PaymentProvider` devuelve `test_mode`.
- Nuevos códigos de error al enviar: `provider_currency` y `provider_needs_email` (422).
- `GET /webhooks/payments/bancard/checkout/{process_id}` (página pública, sin sesión, fuera del contrato JSON como los avisos).

## 8. Datos
- `payment_providers`: columna `test_mode boolean not null default false`.
- `payment_links`: `tenant_id`, `provider`, `link_id`, `order_id`, `ref`, `created_at`; clave `(tenant_id, provider, link_id)`; FK al pedido con `tenant_id`; RLS.
- Secuencia `payment_process_numbers` (bigint) para `shop_process_id` y `id_pedido_comercio`.
- `orders.payment_method` y `payment_providers.provider` aceptan los tres nuevos.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Bancard, Pagopar, dLocal Go | no existen | link de pago y aviso verificado | Son los que pueden usar las empresas de Paraguay |
| Modo de prueba | no aplica | por proveedor | Probar con las claves de prueba sin tocar producción |

## 9. UX
- La tarjeta **Cobros** muestra los cinco proveedores, cada uno con sus campos y sus palabras: «Clave pública» y «Clave privada» (Bancard, Pagopar), «API key» y «Secret key» (dLocal Go). Bancard y dLocal Go tienen el interruptor **Claves de prueba**.
- Debajo de la dirección de avisos, una línea dice dónde pegarla (Bancard: «URL de confirmación» en el portal de comercios; Pagopar: «URL de respuesta» en «Integrar con mi sitio web»). dLocal Go no muestra dirección.
- En el editor del pedido, un proveedor que no sirve para la moneda o para el contacto aparece desactivado con el motivo.
- La página de pago de Bancard es simple: el nombre de la empresa, el pedido y el total, y el formulario de Bancard.

## 10. Observabilidad y auditoría
- `omni.catalog.payment_notices` por proveedor y resultado, como en la spec 0067.
- Auditoría `catalog.payment_provider_changed` sin las claves; el modo de prueba sí queda.

## 11. Tests
- Unitarios del adaptador de cada proveedor contra el falso: crear, verificar avisos buenos y malos, leer montos.
- Integración: enviar un pedido con cada proveedor, pagar en el falso y ver el pedido pagado; aviso con token malo; aviso repetido; aviso de un link viejo después de cambiar el pedido; moneda no PYG; contacto sin correo con Pagopar.
- Aislamiento: el aviso de una empresa nunca toca otra; `payment_links` sembrada y declarada.
- Web: campos y palabras por proveedor, interruptor de prueba, proveedor desactivado en el editor.

## 12. Criterios de aceptación
- [ ] Dado Bancard conectado con claves de prueba, cuando envío un pedido en PYG y el cliente paga en la página de omni, entonces el pedido queda pagado.
- [ ] Dado Pagopar conectado, cuando envío un pedido y Pagopar avisa el pago, entonces el pedido queda pagado y omni contesta el mismo `resultado`.
- [ ] Dado dLocal Go conectado, cuando llega un aviso, entonces omni lee el pago con mis claves y lo marca pagado solo si dice `PAID` con el monto del pedido.
- [ ] Dado un aviso con token falso, entonces el pedido no cambia.
- [ ] Dada una empresa en ARS, entonces Bancard y Pagopar aparecen desactivados en el editor.

## 13. Rollout
- Sin feature flag: un proveedor no conectado no aparece en el editor.
- Dos PR: esta spec (solo documentación) y la implementación de los tres, con el servidor falso, las pantallas y una guía por proveedor en `docs/guides/catalog/payments/`.
- Las direcciones de los proveedores se pueden cambiar para el falso con `BANCARD_API_BASE_URL`, `PAGOPAR_API_BASE_URL` y `DLOCALGO_API_BASE_URL`, que no se aceptan en producción.

## 14. Clarificaciones
Decididas por mí el 2026-12-30 con la regla de Diego «Continúa automáticamente» (2026-12-24):
- P: ¿dLocal o dLocal Go? → R: dLocal Go. Es el producto de dLocal para comercios chicos, con alta en línea y claves en el panel, y cobra en Paraguay. La API de dLocal pide contrato e IPs autorizadas, que una empresa que recién empieza con omni no tiene.
- P: ¿Bancard con link de Bancard o página de omni? → R: página de omni con el iframe de Bancard. Es la forma que Bancard documenta hoy; el link viejo de la v0.3 ya no está en la especificación nueva.
- P: ¿Reversar en Bancard al cancelar un pedido? → R: no. Una reversa devuelve dinero y Bancard solo la deja el mismo día; mejor que lo decida una persona en el portal de Bancard.
- P: ¿Confiar en el aviso de dLocal Go? → R: no: omni lee el pago con las claves de la empresa, como hace con Mercado Pago, porque no encontré una firma publicada del aviso.
- P: ¿Pagopar con datos inventados del comprador cuando faltan? → R: no. Pagopar pide nombre y correo; sin correo del contacto el editor avisa y no se envía con Pagopar.
- P: ¿Una guía por proveedor? → R: sí, como pidió Diego: `docs/guides/catalog/payments/{BANCARD,PAGOPAR,DLOCALGO}.md`, y también Mercado Pago y Stripe pasan a su archivo, con un índice en la guía del catálogo.

## 15. Preguntas abiertas
- Pagopar: confirmar con una cuenta real que su pantalla de pago no pide datos del comprador que omni no manda, y que la categoría `"909"` sirve para cualquier comercio.
- Bancard: confirmar con claves de prueba que la consulta de una confirmación inexistente responde `PaymentNotFoundError` (omni la usa para probar las claves).
- dLocal Go: confirmar en el ambiente de pruebas el cuerpo exacto del aviso (omni acepta `payment_id` o `id`).

## 16. Notas de implementación
- El editor del pedido no muestra desactivados los proveedores que no cobran en la moneda de la empresa: los deja fuera y dice cuáles quedaron fuera y por qué. Un borrador que ya tenía ese proveedor lo conserva, y el envío responde `provider_currency`.
- La falta de email del cliente para Pagopar se ve al enviar (`provider_needs_email`); el editor lo avisa antes con un texto cuando el cobro es Pagopar.
- La página de pago de Bancard que sirve omni muestra solo el formulario de Bancard, sin el nombre de la empresa ni el total, porque el formulario ya muestra el monto.
- dLocal Go sigue mostrando la dirección de avisos en su tarjeta, con el texto de que no hace falta pegarla, como Mercado Pago.
- Hay una guía por proveedor en `docs/guides/catalog/payments/`, y la guía del catálogo enlaza al índice.
