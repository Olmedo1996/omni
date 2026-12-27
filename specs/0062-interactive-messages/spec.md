# 0062 · Mensajes con opciones (botones y listas)

**Estado:** Approved · **Módulo dueño:** `conversations` y `channels` · **Fecha:** 2026-12-27

## 1. Problema
Para preguntar «¿Qué necesitas? Ventas / Soporte / Pagos» hoy hay que escribir una lista y esperar que el cliente responda con texto libre. WhatsApp, Messenger, Instagram, Telegram y el widget tienen botones, y en Chatwoot solo los puede mandar un bot (ver `docs/research/interactive-messages-chatwoot-providers.md`). Es la primera mitad del punto 10 del plan 07; el constructor de flujos (0063) se apoya en esto.

## 2. Objetivos / No objetivos
Objetivos:
- Que una persona mande desde el compositor un mensaje con 1 a 10 opciones (título y descripción opcional).
- Que las respuestas guardadas y la acción «Enviar mensaje» de las reglas también lleven opciones.
- Enviar cada mensaje en la mejor forma del canal y, donde no hay botones, como texto numerado.
- Guardar qué opción eligió el cliente, toque el botón o escriba el número o el título.
- Una condición de regla «Opción elegida», para reaccionar a la respuesta sin esperar a los flujos.

No objetivos (por ahora):
- Botones con enlace o llamada, carruseles, catálogos y WhatsApp Flows (formularios de Meta).
- Imagen o video como encabezado de las opciones.
- Plantillas de WhatsApp con botones (ya se mandan como plantilla, spec 0020).
- Que el asistente de IA mande opciones.
- El constructor de flujos (spec 0063).

## 3. Actores, tenant y permisos
- Quien puede escribir en la conversación puede mandar opciones (mismo permiso que responder).
- Quien administra respuestas guardadas y reglas puede ponerles opciones.
- El tenant sale de la sesión o del token del webhook; la respuesta del cliente se busca solo dentro de su conversación.

## 4. Flujos
### Principal
1. En el compositor, el agente escribe el texto y toca **Opciones**. Agrega opciones (título y, si quiere, descripción) y envía.
2. omni valida los límites y manda el mensaje según el canal:
   - WhatsApp: hasta 3 opciones sin descripción, botones de respuesta; si no, lista con el botón «Ver opciones» (editable).
   - Messenger e Instagram: respuestas rápidas (las descripciones no se ven).
   - Telegram: teclado con un botón por fila.
   - Widget: botones debajo del mensaje.
   - Correo y canales sin botones: el texto seguido de la lista numerada.
3. El cliente toca una opción. Entra como su mensaje, con el título como texto, citando el mensaje con opciones, y con la opción elegida.
4. En omni, el mensaje con opciones muestra «Eligió: Pagos».

### Alternativos y de fallo
- El cliente escribe «2», «2.» o el título (sin importar mayúsculas ni acentos): si el último mensaje enviado de la conversación es un mensaje con opciones de los últimos 7 días, cuenta como esa opción.
- El cliente toca otra opción después: la nueva respuesta queda como la elegida; todas quedan en el hilo.
- Una pulsación con un dato que no corresponde a un mensaje con opciones de esa conversación entra como texto común.
- Fuera de la ventana de 24 h de WhatsApp, se rechaza como cualquier mensaje libre (422 `window_closed`).
- El proveedor rechaza el envío: queda fallido con su motivo.

## 5. Reglas de negocio e invariantes
- Texto: 1 a 1024 caracteres (límite de los botones de WhatsApp). Opciones: 1 a 10. Título: 1 a 20 caracteres, sin repetir dentro del mensaje (sin importar mayúsculas ni acentos). Descripción: hasta 72. Botón de la lista: hasta 20.
- Las opciones van con texto, sin archivos ni cita (422).
- Cada opción tiene una clave de su posición («1» a «10»). Al proveedor se le manda `o:<id del mensaje>:<clave>` como dato de la opción (cabe en los 64 bytes de Telegram).
- La respuesta del cliente es un mensaje entrante con `reply_to_id` al mensaje con opciones y `chosen_option` con la clave; solo se acepta si ese mensaje es de la misma conversación.
- Un mensaje con opciones no se puede editar.
- En Telegram, omni llama `answerCallbackQuery` en cada pulsación, para que la app no quede esperando.

## 6. Concurrencia e idempotencia
- El envío usa `client_message_id`, como cualquier mensaje.
- La pulsación se reconoce por el id del proveedor (el mensaje de WhatsApp, Messenger o Instagram, o el `callback_query` de Telegram): un webhook repetido no la duplica.
- La respuesta elegida se actualiza dentro del mismo bloqueo de la conversación que guarda el mensaje entrante; gana la última en llegar.

## 7. Contratos
- `POST /conversations/{id}/messages` acepta `options: {items: [{title, description?}], list_button?}`.
- El mensaje suma `options: {items: [{key, title, description}], list_button, chosen_key, chosen_at}` y, en una respuesta, `chosen_option: {key, title}`.
- Respuestas guardadas: `options` con la misma forma. Reglas: la acción `send_message` acepta `options`; condición nueva `chosen_option` (igual a un título).
- Bandeja: `capabilities.options` dice si el canal muestra botones (`false`: texto numerado).
- Widget: el visitante manda `option` (`message_id`, `key`).
- Errores: 422 con campos (`options`, `options.items[i].title`…), 422 `options_with_files`.
- Webhooks de proveedores: WhatsApp `interactive.button_reply` y `list_reply`; Messenger e Instagram `quick_reply.payload`; Telegram `callback_query` (se agrega a `allowed_updates`, y la revisión de salud vuelve a registrar el webhook si falta).

## 8. Datos
- `message_options` (message_id PK, tenant_id, items jsonb, list_button NULL, chosen_key NULL, chosen_at NULL, created_at). FK compuesta con tenant. RLS.
- `messages.chosen_option text NULL`, con un check que exige `reply_to_id` y dirección entrante.
- `replies.options jsonb NULL` para las respuestas guardadas.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Quién manda opciones | solo bots y API | personas, respuestas guardadas y reglas | es lo que más se usa |
| Títulos largos | Meta rechaza | se valida antes | no fallar al enviar |
| Respuesta | solo el texto | la opción elegida | sirve para reglas y flujos |
| Instagram | no | respuestas rápidas | mismo trato que Messenger |
| Sin botones | nada | texto numerado y respuesta escrita | correo y escritorio |

## 9. UX
- Compositor: botón **Opciones** que abre, encima del texto, la lista editable (título, descripción, quitar, ordenar) y, si son más de 3 o alguna tiene descripción, el campo «Texto del botón» con «Ver opciones». Un aviso dice cómo se verá en el canal («Se verá como lista», «Se verá como texto numerado»).
- Hilo: el mensaje muestra las opciones como fichas; la elegida resaltada con «Eligió: …». La respuesta del cliente se ve como su mensaje citando el original.
- Respuestas guardadas: misma lista en el formulario. Reglas: opciones en «Enviar mensaje» y la condición «Opción elegida».
- Textos en es y en; es de referencia.

## 10. Observabilidad y auditoría
- Métrica `omni.messages.options` por canal y resultado (`sent`, `chosen_button`, `chosen_typed`). Logs sin textos.

## 11. Tests
- Unitarios: validación de límites y títulos repetidos; elección de forma por canal; lectura de las pulsaciones de cada canal; respuesta escrita por número y por título.
- Integración con los proveedores falsos: envío y respuesta en WhatsApp (botones y lista), Messenger, Telegram (con `answerCallbackQuery`) y widget; correo con texto numerado.
- Aislamiento: la tabla nueva; una pulsación con el id de un mensaje de otra empresa entra como texto común.
- Web: crear opciones en el compositor, ver la elegida.
- E2E: mandar opciones al widget y elegir.

## 12. Criterios de aceptación
- [ ] Dado un WhatsApp con la ventana abierta, cuando el agente manda 3 opciones, el cliente ve botones; con 4, una lista.
- [ ] Cuando el cliente toca una opción, omni muestra «Eligió: …» y su respuesta cita el mensaje.
- [ ] Cuando el cliente escribe «2» por correo, cuenta como la segunda opción.
- [ ] Una regla con la condición «Opción elegida» se dispara con la respuesta.

## 13. Rollout
Migración nueva. Sin bandera: el botón aparece en todos los canales. Las bandejas de Telegram se vuelven a registrar solas en la próxima revisión de salud para recibir las pulsaciones.

## 14. Clarificaciones
- P: ¿Botones o lista en WhatsApp lo elige el agente? → R: omni, por la cantidad y las descripciones, como hace Chatwoot; el agente ve el aviso (recomendación propia aprobada según la regla de Diego de 2026-12-24).
- P: ¿Una sola respuesta por mensaje? → R: no; vale la última, porque el cliente puede cambiar de idea.
- P: ¿Instagram con lista numerada para la computadora? → R: no, para no repetir las opciones en el teléfono; el cliente puede escribir el título.

## 15. Preguntas abiertas
Ninguna.

## 16. Correcciones durante la implementación
- La tabla de mensajes no exige `reply_to_id` junto a la opción elegida: la referencia es `ON DELETE SET NULL`, y una cita borrada dejaría la fila inválida. La respuesta igual cita el mensaje al entrar.
- La métrica `omni.messages.options` cuenta solo por resultado (`sent`, `chosen_button`, `chosen_typed`), sin el canal, para no sumar etiquetas.
- La respuesta escrita cuenta solo si el último mensaje enviado (no nota) de la conversación es el de opciones y tiene 7 días o menos; un número fuera de rango o un texto que no coincide entra como texto común.
- El chat web ignoraba la cita del visitante (`reply_to_message_id`); se corrigió junto con la opción elegida.
- El botón de la lista de WhatsApp es «Ver opciones» cuando no se escribe otro.
- Instagram no recibe el texto numerado además de las respuestas rápidas (§14).
- El simulador de WhatsApp (`make whatsapp-fake`) guarda las opciones enviadas y acepta `tap` y `option` en `/_fake/inbound`; el de Telegram suma `/_fake/tap`. La guía es `docs/guides/options/README.md`.
