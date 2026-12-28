# Ocultar datos sensibles: Chatwoot y otras mesas de ayuda

> Referencia de comportamiento para la spec 0066. Chatwoot v4.21.0: solo se lee comportamiento, nunca `enterprise/`, y se cita como `ruta:línea @v4.21.0`. Las demás se leen en su documentación pública (diciembre de 2026).

## 1. Chatwoot

La parte abierta de Chatwoot no oculta datos en las conversaciones:

- No hay reglas que detecten tarjetas, documentos o contraseñas en los mensajes, ni una acción para tapar un texto ya guardado. La búsqueda de `redact`, `mask` y `pii` en `app/`, `lib/` y `config/` solo encuentra lo que se lista acá abajo.
- Cuando una tienda de Shopify pide borrar sus datos, Chatwoot borra la integración (`app/controllers/webhooks/shopify_controller.rb:2-16, 57-90 @v4.21.0`). Borra la integración entera, no un dato de un mensaje.
- Al importar conversaciones de Intercom guarda en los metadatos si la parte venía `redacted` (`app/services/data_imports/intercom/source.rb:166 @v4.21.0`). No oculta nada por su cuenta.
- Los secretos de los ajustes (contraseñas de correo, tokens) se muestran tapados en los formularios. Lo mismo hace libredesk (`frontend/cypress/e2e/ui/notificationSettingsForm.cy.js:79-115`). omni ya lo hace desde la spec 0010.

Quien necesita ocultar datos en Chatwoot borra la conversación o el contacto entero.

## 2. Intercom: reglas al guardar

([Redacting sensitive data in conversations with custom rules](https://www.intercom.com/help/en/articles/13925174-redacting-sensitive-data-in-conversations-with-custom-rules))

- Dos reglas propias, que se encienden o apagan: **tarjeta**, con 15 o 16 dígitos que pasan el algoritmo de Luhn, de la que deja los 4 últimos (`****9561`), y **número de seguridad social** de EE. UU., de 9 dígitos, que tapa entero.
- Hasta **10 reglas propias** con una expresión regular y un nombre. Tapan todo lo que coincide con asteriscos. La expresión se valida al guardar, y si tarda demasiado en un mensaje, esa regla se salta en ese mensaje.
- Si dos reglas se pisan, gana la coincidencia más larga.
- Oculta **al guardar el mensaje**, antes de que lo vea el equipo y antes de que lo lea la IA. El original se pisa y no se puede recuperar, así que un falso positivo también es para siempre.
- Vale para los mensajes del cliente y del equipo, en el chat web, las apps y el correo que llega. Las respuestas de su IA no pasan por las reglas.

## 3. Zendesk: tarjetas automáticas y ocultar a mano

([Automatically redacting credit card numbers](https://support.zendesk.com/hc/en-us/articles/4408822124314-Automatically-redacting-credit-card-numbers-from-tickets), [Redacting ticket content](https://support.zendesk.com/hc/en-us/articles/4408846470170-Redacting-ticket-content))

- **Tarjetas automáticas** (una casilla del admin): números de 12 a 19 dígitos que pasan Luhn y tienen el prefijo y el largo de una marca conocida. Se saltan los que empiezan con `+` y los que parecen teléfonos o direcciones web. Deja los 6 primeros y los 4 últimos. El número completo no queda ni en la base ni en los registros: solo está en memoria el tiempo justo para revisarlo.
- Lo que ya estaba guardado antes de encender la casilla no se toca.
- **Ocultar a mano**: los admins, y los roles con ese permiso, marcan un texto, una imagen o un adjunto de un mensaje o una nota. El cambio es para siempre, queda en el registro de eventos del ticket y suma una etiqueta para encontrarlos.
- Lo que ya salió de Zendesk (el correo que recibió el cliente, una red social, una integración) no se borra. Zendesk lo dice en la pantalla.

## 4. Qué toma omni

| Tema | Intercom | Zendesk | omni (spec 0066) |
|---|---|---|---|
| Cuándo | al guardar | al guardar | al recibir el webhook y al guardar: el original no llega a la base, ni a la IA, ni a la búsqueda |
| Tarjetas | Luhn, 15-16 dígitos, deja 4 | Luhn y marca, 12-19, deja 6 y 4 | Luhn y marca, 13-19 dígitos con espacios o guiones, deja los 4 últimos |
| Documentos | SSN de EE. UU. | no | CUIT/CUIL, CBU/CVU y CPF, con su dígito verificador; el resto, con reglas propias |
| Contraseñas | no | no | después de «contraseña», «clave», «PIN», «CVV» o «código» seguidos de `:` o `=` |
| Reglas propias | 10, con tiempo máximo | no | 10, en RE2 (tiempo lineal, sin tiempo máximo) y con **Probar** antes de guardar |
| A mano | no | sí, para siempre | sí, con permiso propio y registro de auditoría |
| Lo ya guardado | no | no | **Revisar el historial** con las reglas encendidas, cuando el admin lo pide |
