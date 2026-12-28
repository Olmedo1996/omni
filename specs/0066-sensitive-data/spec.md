# 0066 · Ocultar datos sensibles

**Estado:** Approved · **Módulo dueño:** privacy (nuevo; con conversations, channels, ai y webchat) · **Fecha:** 2026-12-28

## 1. Problema
Los clientes mandan por el chat lo que no deberían: el número de la tarjeta para pagar, la clave del home banking, el CUIT para una factura, el CBU para una devolución. omni guarda ese texto tal cual en el mensaje, en el recibo del webhook, en la búsqueda, en la vista previa de la lista, en las versiones de un mensaje editado y en lo que lee la IA. Cualquiera del equipo que abre la conversación lo ve, y un webhook de salida se lo manda a otro sistema.

Es el punto 13 del plan 07 ([ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md)): «Tapar números de tarjeta, contraseñas y documentos en el historial». Chatwoot no lo tiene en su parte abierta; Intercom oculta al guardar con reglas, y Zendesk oculta tarjetas solas y deja ocultar a mano ([investigación](../../docs/research/sensitive-data-redaction.md)).

## 2. Objetivos / No objetivos
**Objetivos**
- Reglas propias de omni, que el admin enciende o apaga: **tarjetas**, **contraseñas y códigos**, **CUIT/CUIL**, **CBU/CVU** y **CPF**.
- Hasta 10 **reglas propias** de la empresa con una expresión regular, con **Probar** antes de guardar.
- Ocultar **antes de guardar**: el texto original no llega a la base, ni a la búsqueda, ni a la IA, ni a los webhooks de salida.
- Vale para los mensajes del contacto (todos los canales, también las ediciones y los comentarios), los del equipo y las notas, el asunto y el HTML de un correo, y lo que la IA lee de una imagen o un audio.
- Marcar el mensaje: «Datos ocultos: tarjeta», para que el equipo sepa que hubo algo.
- **Ocultar a mano** un texto o un archivo de un mensaje ya guardado, con permiso propio.
- **Revisar el historial** con las reglas encendidas, cuando el admin lo pide.

**No objetivos (esta spec)**
- Leer imágenes o PDF para tapar lo que se ve en ellos. Se tapa el texto que la IA ya sacó de ellos (spec 0054), no la imagen.
- Borrar lo que ya salió de omni: el mensaje en WhatsApp o Telegram, el correo que recibió el cliente, el webhook que ya se entregó. La pantalla lo dice.
- Números dictados en un audio con palabras («cuatro cinco cero…»). La transcripción se tapa solo si trae los dígitos.
- Un modo «ver el original»: lo que se oculta no se guarda en ningún lado.
- Ocultar en las respuestas guardadas, macros, plantillas, artículos o campañas, que escribe el equipo a propósito.

## 3. Actores, tenant y permisos
- **Admin** (`privacy.manage`, nuevo): enciende y apaga las reglas, crea las propias y pide **Revisar el historial**.
- **Admin y supervisor** (`messages.redact`, nuevo): ocultan a mano un texto o un archivo de un mensaje o una nota. Los roles propios de la spec 0056 pueden tener los dos permisos.
- **omni** (sistema): aplica las reglas al recibir y al guardar.
- Todo vive por empresa (RLS). Las reglas de una empresa nunca se aplican a otra.

## 4. Flujos
### 4.1 Mensaje que llega
1. El canal recibe el webhook (o lee el correo) y lo convierte en un evento.
2. Antes de guardar el recibo, omni aplica las reglas de la empresa al texto, al asunto y al HTML del evento, y anota qué tipos encontró.
3. El recibo, el mensaje, la vista previa, la búsqueda, las notificaciones, la IA y los webhooks de salida reciben solo el texto oculto.
4. En la conversación el mensaje muestra `**** **** **** 9561` y la marca «Datos ocultos: tarjeta».

Los mensajes del visitante del chat web y las ediciones que llegan siguen el mismo camino al guardar.

### 4.2 Mensaje del equipo
1. Un agente manda una respuesta o una nota con un número de tarjeta.
2. omni la oculta al guardarla, así que el cliente recibe el texto oculto. La respuesta del envío dice qué tipos ocultó.
3. El panel muestra «omni ocultó un número de tarjeta antes de enviarlo».

Lo mismo para las respuestas de la IA, las de las reglas, los flujos y la API pública.

### 4.3 Lo que la IA lee
La transcripción de un audio y la lectura de una imagen (spec 0054), las preguntas al copiloto (spec 0041) y las memorias del contacto (spec 0064) pasan por las mismas reglas al guardarse.

### 4.4 Ajustes
**Ajustes → Empresa → Datos sensibles** (solo admins):
- Una casilla por regla de omni, con un ejemplo de lo que tapa.
- **Reglas propias**: nombre y expresión, hasta 10. **Probar** con un texto de ejemplo muestra cómo queda, con las reglas de omni encendidas y la propia.
- Guardar vale para lo que llega desde ese momento.

### 4.5 Ocultar a mano (segunda entrega)
1. En el menú de un mensaje, **Ocultar datos**. Se elige el texto a tapar (o **Todo el texto**) y los archivos.
2. Confirmación: «Lo que ocultes se borra de omni para siempre. Si ya se envió al cliente o a otro sistema, allí sigue igual».
3. omni cambia el texto por `********`, borra las versiones anteriores del mensaje, el texto del recibo, el HTML del correo y, para un archivo, el archivo y lo que la IA leyó de él. Queda la marca «Datos ocultos: a mano».

### 4.6 Revisar el historial (segunda entrega)
1. En **Datos sensibles**, **Revisar el historial** con las reglas que están encendidas, con confirmación («no se puede deshacer»).
2. Un trabajo en segundo plano recorre los mensajes, las versiones, los recibos y las lecturas de la IA por tandas, y oculta lo que encuentra.
3. La pantalla muestra el avance y, al terminar, cuántos mensajes cambiaron. Solo hay una revisión a la vez por empresa.

### Alternativos y de fallo
- Regla propia inválida (no compila, coincide con el texto vacío, más de 300 caracteres): `422 invalid_pattern` con el motivo, y no se guarda.
- Ajustes cambiados por otro mientras tanto: `409 version_conflict`.
- Si leer las reglas falla al recibir un webhook, omni no guarda el texto sin ocultar: el webhook responde `503` y el proveedor lo vuelve a mandar.
- Un mensaje ya oculto que llega otra vez (reintento) queda igual: ocultar dos veces no cambia nada.
- Ocultar a mano un mensaje que ya no existe: `404`; con un rango fuera del texto: `422 invalid_range`.

## 5. Reglas de negocio e invariantes
### 5.1 Reglas de omni
| Regla | Qué tapa | Cómo queda |
|---|---|---|
| Tarjetas (`card`) | 13 a 19 dígitos, con espacios o guiones entre grupos, que pasan Luhn y tienen el prefijo de una marca (Visa, Mastercard, American Express, Diners, Discover, JCB, Maestro, Cabal, Naranja). No tapa un número que empieza con `+` | `**** **** **** 9561`: los 4 últimos, con sus espacios o guiones |
| Contraseñas y códigos (`secret`) | la palabra «contraseña», «clave», «password», «PIN», «CVV», «CVC», «código de seguridad» o «token», seguida de `:` o `=`, y el valor que sigue (sin espacios, hasta 64 caracteres) | `contraseña: ********` (siempre 8) |
| CUIT/CUIL (`ar_tax_id`) | 11 dígitos (con o sin guiones `XX-XXXXXXXX-X`) con prefijo válido y dígito verificador correcto | `**-********-*` |
| CBU/CVU (`ar_bank_account`) | 22 dígitos con sus dos dígitos verificadores correctos | 22 `*` |
| CPF (`br_tax_id`) | 11 dígitos (o `XXX.XXX.XXX-XX`) con sus dos dígitos verificadores, sin todos iguales | `***.***.***-**` |

- Por defecto solo **Tarjetas** está encendida, en las empresas nuevas y en las que ya existen. Las demás las enciende el admin.
- Un número que forma parte de uno más largo no cuenta: los dígitos de la coincidencia no pueden tener otro dígito pegado antes o después.

### 5.2 Reglas propias
- Expresión RE2 (la de Go): corre en tiempo lineal, así que no hace falta un tiempo máximo. Hasta 300 caracteres, no puede coincidir con el texto vacío.
- Cada coincidencia se tapa con `*`, uno por carácter que no sea espacio.
- Un nombre de hasta 60 caracteres, que es lo que dice la marca del mensaje.

### 5.3 Cómo se aplican
- Todas las reglas encendidas buscan sobre el texto original. Si dos coincidencias se pisan, gana la más larga, y con el mismo largo la que empieza antes.
- En el HTML de un correo las reglas se aplican al texto, nunca dentro de las etiquetas.
- El texto oculto tiene el mismo largo o menos que el original, así que nunca pasa el límite del mensaje.
- La marca del mensaje (`redactions`) lista los tipos encontrados, sin repetir y sin el valor. Un mensaje editado suma los de cada versión.
- Ocultar es para siempre: no hay forma de ver el original, tampoco para un admin ni desde **Ver lo que decía** (spec 0055).

## 6. Concurrencia e idempotencia
- Las reglas se leen dentro de la transacción que guarda el texto; un cambio de reglas vale para lo que se guarda después.
- Ocultar un texto ya oculto no cambia nada, así que el reintento de un webhook o de un trabajo deja el mismo resultado.
- Los ajustes llevan `version`: `PUT` con una versión vieja da `409 version_conflict`.
- Ocultar a mano bloquea el mensaje (`FOR UPDATE`) como la edición de la spec 0055.
- Revisar el historial es un trabajo por empresa (clave única: la empresa). Avanza por tandas de 500 con `SKIP LOCKED` y guarda hasta dónde llegó, así que un corte sigue desde ahí.

## 7. Contratos
- `GET /privacy/settings` (`privacy.manage`) → `{rules: {card, secret, ar_tax_id, ar_bank_account, br_tax_id: boolean}, custom: [{id, name, pattern}], version}`.
- `PUT /privacy/settings` (`privacy.manage`) con el mismo cuerpo → el nuevo estado. Errores: `409 version_conflict`, `422 invalid_pattern` (con el índice de la regla), `422 too_many_rules`.
- `POST /privacy/test` (`privacy.manage`) con `{text, rules, custom}` → `{text, found: [kind]}`. No guarda nada; texto de hasta 2000 caracteres. Límite: 60 por minuto por persona.
- `Message` gana `redactions: [string]` (`card`, `secret`, `ar_tax_id`, `ar_bank_account`, `br_tax_id`, `custom:<nombre>`, `manual`).
- La respuesta del envío (`POST /conversations/{id}/messages`) ya devuelve el mensaje: el panel lee `redactions` de ahí.
- Segunda entrega: `POST /conversations/{id}/messages/{messageId}/redact` (`messages.redact`) con `{ranges: [{start, end}], all_text, attachment_ids}`; `POST /privacy/history-review` y `GET /privacy/history-review` (`privacy.manage`).
- Eventos: `message.updated` como hoy cuando se oculta a mano o en la revisión. Ningún evento nuevo.

## 8. Datos
- `privacy_settings`: una fila por empresa (`tenant_id` PK, `rules text[]` con las reglas de omni encendidas, `custom jsonb` con las propias, `version`, `updated_by`, `updated_at`). Sin fila vale «solo tarjetas». RLS.
- `messages.redactions text[] NOT NULL DEFAULT '{}'`.
- Segunda entrega: `privacy_reviews` (`tenant_id`, estado, hasta dónde llegó, cuántos cambió, quién la pidió, fechas). RLS.
- Las reglas propias son configuración, no datos de clientes: no se borran por retención.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Ocultar en mensajes | no existe en la parte abierta | reglas al recibir y al guardar | El dato no llega a la base ni a la IA |
| Reglas | — (Intercom: 2 propias y 10 de la empresa) | 5 propias pensadas para la región y 10 de la empresa, con **Probar** | CUIT, CBU y CPF tienen dígito verificador: casi sin falsos positivos |
| A mano | — (Zendesk: sí) | sí, con permiso propio y auditoría | Para lo que ninguna regla reconoce |
| Lo ya guardado | — (Intercom y Zendesk: no) | Revisar el historial a pedido | Las reglas nuevas también sirven para lo viejo |

## 9. UX
- **Ajustes → Empresa → Datos sensibles**: grilla de formulario de la spec 0057. Una casilla por regla de omni con su ejemplo («`4509 9535 6623 3704` queda `**** **** **** 3704`»). **Reglas propias** con **Agregar regla**, nombre, expresión y **Quitar**. **Probar**: un cuadro de texto y el resultado al lado. Aviso fijo: «Lo que se oculta no se puede recuperar. Vale para lo que llega desde que guardas».
- **Conversación**: el mensaje oculto lleva una marca chica con un candado, «Datos ocultos: tarjeta», con la explicación al pasar el mouse. Lo que se tapó se ve como en el texto (`****`).
- **Composer**: después de enviar, un aviso «omni ocultó un número de tarjeta antes de enviarlo».
- **Chat web**: el visitante ve su mensaje ya oculto cuando llega la respuesta del servidor.
- Estados: cargando, error con **Reintentar**, guardado.

## 10. Observabilidad y auditoría
- Métricas: `privacy_redactions_total{kind,source}` (source: inbound, outbound, ai, manual, review), `privacy_settings_errors_total`.
- Logs: nunca el texto, ni el original ni el oculto. Solo ids, tipos y cantidades.
- Auditoría: `privacy.settings_changed` (qué reglas cambiaron, sin las expresiones), y en la segunda entrega `messages.redacted` (mensaje, tipos y archivos) y `privacy.history_review_started` / `_finished` (cuántos).

## 11. Tests
- **Unitarios**: cada regla con casos buenos y falsos positivos (teléfonos, números de pedido, CBU con un dígito mal, CUIT con prefijo raro, tarjeta que falla Luhn, `+54…`); coincidencias pisadas; HTML con la tarjeta partida entre etiquetas; reglas propias inválidas; ocultar dos veces.
- **Integración**: WhatsApp con tarjeta llega oculto al recibo, al mensaje, a la vista previa y a la búsqueda (buscar los dígitos no lo encuentra); respuesta del agente con tarjeta se entrega oculta; correo con tarjeta en asunto y HTML; edición que llega; transcripción; regla propia; ajuste apagado deja el texto igual.
- **Concurrencia**: dos `PUT` con la misma versión: uno da `409`.
- **Aislamiento**: los endpoints nuevos y `privacy_settings` se declaran en `tests/isolation`; las reglas de una empresa no tocan los mensajes de otra.
- **E2E**: encender CUIT/CUIL, probar un texto, y ver un mensaje del simulador oculto con su marca.

## 12. Criterios de aceptación
- [ ] Dado que la regla de tarjetas está encendida, cuando un cliente escribe `4509 9535 6623 3704`, entonces la conversación muestra `**** **** **** 3704` con «Datos ocultos: tarjeta», y buscar `4509` no lo encuentra.
- [ ] Dado un agente que envía una tarjeta, entonces el cliente recibe el número oculto y el panel avisa.
- [ ] Dada una regla propia `PED-\d{6}`, cuando llega «mi pedido es PED-123456», entonces queda `**********`.
- [ ] Dada una regla propia que no compila, cuando la guardo, entonces veo el error y no se guarda.
- [ ] Dadas las reglas apagadas, entonces los mensajes quedan como llegan.
- [ ] Dado un mensaje con datos, cuando lo oculto a mano, entonces el texto y sus versiones anteriores desaparecen de omni y el registro de auditoría lo dice (segunda entrega).

## 13. Rollout
- Sin feature flag. La migración crea las tablas; sin fila, la empresa tiene solo **Tarjetas** encendida, también las que ya existen.
- Lo ya guardado no cambia hasta que el admin pide **Revisar el historial**.
- Dos PR: la primera trae las reglas, los ajustes, ocultar al recibir y al guardar, la marca y el aviso; la segunda, ocultar a mano y revisar el historial.

## 14. Clarificaciones
Decididas por mí el 2026-12-28 con la regla de Diego «Continúa automáticamente» (2026-12-24):
- P: ¿Ocultar también lo que escribe el equipo, aunque el cliente lo reciba oculto? → R: sí, como Intercom. Un agente no debería mandar una tarjeta completa, y el texto que guarda omni tiene que ser el mismo que se envió.
- P: ¿Guardar el original cifrado para un admin? → R: no. Tener el original en algún lado es justamente lo que se quiere evitar.
- P: ¿Qué reglas encendidas por defecto? → R: solo tarjetas: con Luhn y prefijo de marca casi no tiene falsos positivos, y un falso positivo no se puede deshacer.
- P: ¿DNI o cédula? → R: no como regla de omni: 7 u 8 dígitos sin verificador se confunden con teléfonos y pedidos. La empresa que lo necesita lo hace con una regla propia.
- P: ¿«mi contraseña es Hola123» sin dos puntos? → R: no: «es» aparece en demasiadas frases normales. Solo después de `:` o `=`.
- P: ¿Tiempo máximo para las reglas propias, como Intercom? → R: no hace falta: RE2 corre en tiempo lineal.
- P: ¿Qué hacer si no se pueden leer las reglas al recibir? → R: no guardar el texto sin ocultar; el webhook responde `503` y el proveedor reintenta.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación

PR 1 (reglas, ajustes y ocultar al recibir y al guardar):
- Una tarjeta conserva sus espacios o guiones: `4509-9535-6623-3704` queda `****-****-****-3704`. Así el texto oculto nunca es más largo que el original.
- Los mensajes que llegan por webhook o por correo se ocultan dos veces: al guardar el recibo (canales) y al guardar el mensaje (conversaciones). La segunda no encuentra nada; las marcas del recibo viajan con el evento (`redacted`) hasta el mensaje, también en las ediciones que llegan.
- Ocultar también el borrador que se le pide mejorar a la IA (Mejorar con IA) y la pregunta al copiloto, antes de mandarlos al modelo: el objetivo «no llega a la IA» vale para todo lo que omni le manda.
- En las plantillas de WhatsApp se ocultan también los valores de las variables, porque son los que viajan al proveedor.
- Un mensaje que el proveedor reenvía como contenido real después de haberlo mandado como «no soportado» se oculta igual, pero no guarda la marca: es un caso raro y no deja el dato a la vista.
- El aviso del composer se muestra en el mismo lugar que los demás avisos de la bandeja, con los nombres de lo que se ocultó.
- La E2E corre en una empresa propia: unas reglas guardadas en la empresa demo cambiarían los textos que esperan las demás pruebas.

PR 2 (ocultar a mano):
- La segunda entrega se parte en dos: ocultar a mano (esta) y revisar el historial (la siguiente), para que cada una se pruebe sola.
- Los rangos cuentan caracteres (puntos de código), no bytes ni unidades UTF-16; el panel convierte la selección del navegador.
- Cada carácter de un rango queda `*` salvo los espacios y saltos de línea, como hacen las reglas; «Todo el texto» queda `********`.
- Ocultar a mano también sube `edit_version`, así una edición que se leyó antes falla con conflicto en vez de devolver el texto.
- El recibo del canal se busca por el id del mensaje en el proveedor (o el id del evento cuando el mensaje no tiene uno) en la conexión de la bandeja; un recibo ya purgado por retención no cambia nada.
- Un archivo que no es del mensaje es `422 file_not_in_message` (no `attachment_not_available`, que es de los envíos).
- Ocultar lo que ya estaba oculto no cambia nada ni escribe otra entrada en la auditoría.
- La pantalla no tiene prueba de pantalla de punta a punta: la cubren la prueba completa del servidor con Telegram falso y una prueba del diálogo en el panel.


PR 3 (revisar el historial):
- La revisión guarda su avance en `privacy_reviews` (etapa y cursor por id), y cada tanda de 500 filas es una transacción propia: si el trabajo se corta, sigue desde la última tanda guardada. Un trabajo corre hasta 30 segundos y luego se vuelve a programar, así nunca choca con el límite de tiempo de los trabajos.
- Las etapas van en orden: mensajes (con sus versiones anteriores y el asunto y el HTML del correo), recibos de los canales y textos leídos de archivos por la IA.
- Las filas de cada tanda se bloquean con `FOR UPDATE` (sin `SKIP LOCKED`, que en 0038 dejó filas sin tocar): un mensaje que alguien edita en ese momento espera a la tanda y luego se edita sobre el texto ya oculto.
- Un mensaje que cambia se publica como una edición (webhook y aviso en tiempo real) y actualiza la vista previa de la conversación si es el último.
- Una revisión que no avanza en 30 minutos se marca `failed` al pedir otra, así un trabajo perdido no bloquea la empresa para siempre.
- La auditoría guarda `privacy.history_review_started` y, al terminar, `privacy.history_review_finished` con cuántos mensajes y cuántos registros más cambiaron, nunca lo que se ocultó.
- El panel mostraba sin texto los errores del formulario de Datos sensibles (y de otros formularios que usaban `FormError` con hijos en vez de `message`); se corrige en un commit aparte.
