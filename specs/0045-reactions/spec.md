# 0045 · Reacciones a mensajes

**Estado:** Approved · **Módulo dueño:** `conversations` · **Fecha:** 2026-12-24

## 1. Problema
Un cliente de WhatsApp responde con un pulgar y omni lo descarta: el agente no se entera y la conversación parece sin respuesta. Tampoco hay forma de contestar con una reacción ni de que el equipo marque una nota como vista o de acuerdo. Chatwoot tiene el mismo hueco ([investigación](../../docs/research/chatwoot-reactions.md)).

## 2. Objetivos / No objetivos
### Objetivos
- Ver las reacciones del cliente en el hilo, en WhatsApp, Telegram (cuando Telegram las informa) y el widget web.
- Que un agente reaccione a un mensaje del cliente y que la reacción llegue al cliente en WhatsApp, Telegram y el widget.
- Reacciones internas del equipo en notas y en canales que no tienen reacciones (correo, simulador): visibles solo en el panel.
- Quitar o cambiar una reacción con el mismo menú.
### No objetivos
- Selector con todos los emojis (pesa demasiado para el panel; quedan seis rápidas).
- Reglas de automatización, webhooks salientes o notificaciones por reacciones.
- Reacciones del cliente por correo o reacciones en la API pública.

## 3. Actores, tenant y permisos
- **Quien puede responder en la conversación** (`conversations.write` y la política de respuesta de la bandeja) reacciona a sus mensajes y notas.
- **Cliente**: reacciona desde su app (WhatsApp, Telegram) o desde el widget con la sesión del visitante, solo en sus conversaciones.
- El tenant sale de la sesión o del webhook de la conexión; el mensaje se busca dentro de ese tenant.

## 4. Flujos
### Principal (agente)
1. El agente pasa el cursor sobre un mensaje y abre el botón de reacción: 👍 ❤️ 🔥 🎉 😢 🙏.
2. Elige una. Se guarda, el hilo la muestra al momento a todos los que miran la conversación y, si el canal las envía, se encola `conversations.send_reaction` en la misma transacción.
3. El job envía el estado actual de la reacción de la empresa a ese mensaje (o la quita) y guarda lo enviado.
4. Elegir la misma otra vez, o **Quitar**, la quita.
### Principal (cliente)
1. El cliente reacciona en WhatsApp, Telegram o el widget.
2. Omni busca el mensaje al que apunta en esa conversación y guarda o reemplaza la reacción del contacto. El hilo muestra el emoji bajo el mensaje.
3. Si la quita, desaparece.
### Alternativos y de fallo
- El proveedor rechaza la reacción (WhatsApp `131009`, mensaje viejo o borrado; Telegram un emoji no admitido): la reacción queda marcada «No se pudo enviar» con el motivo y el agente puede quitarla.
- WhatsApp con la ventana de 24 h cerrada o mensaje de más de 30 días: el servidor responde `422 reaction_unavailable` con el motivo y el menú no ofrece reaccionar.
- Mensaje sin identificador del proveedor (no se envió o falló): `422 reaction_unavailable`.
- Reacción del cliente a un mensaje que omni no tiene: se ignora y se cuenta en una métrica.

## 5. Reglas de negocio e invariantes
1. Una reacción es un solo emoji (con tono de piel, secuencias unidas, banderas y teclas), hasta 32 bytes. Vacío quita.
2. Una reacción por contacto por mensaje.
3. Mensajes que salen al cliente en un canal con reacciones: **una reacción de la empresa** por mensaje; si otro agente reacciona, reemplaza la anterior y el panel muestra quién la puso.
4. Notas y canales sin reacciones: una reacción por agente por mensaje, todas visibles para el equipo y nunca enviadas.
5. Las reacciones de la empresa solo se ofrecen en mensajes del cliente; las internas en notas y en cualquier mensaje de un canal sin reacciones.
6. Una reacción no es un mensaje: no reabre la conversación, no cambia el último mensaje de la lista, no cuenta para SLA, reportes, encuestas, asignación ni reglas, y no notifica.
7. Las rápidas son las mismas en todos los canales y Telegram las admite todas. El cliente puede usar cualquier emoji y se muestra tal cual.

## 6. Concurrencia e idempotencia
- Clave única por (mensaje, quién): `contact`, `business` o el agente. Guardar es `INSERT … ON CONFLICT DO UPDATE`; dos agentes a la vez dejan la última.
- Reacciones del cliente fuera de orden: cada una lleva la hora del proveedor y solo reemplaza a una más vieja.
- Los webhooks repetidos ya se descartan por `webhook_receipts`; una reacción repetida deja el mismo estado.
- El envío es un job único por mensaje mientras está pendiente: varios cambios seguidos terminan en un envío con el estado final. El job compara con lo último enviado y no repite.
- La llamada al proveedor corre fuera de cualquier transacción.

## 7. Contratos
- `PUT /api/v1/conversations/{id}/messages/{messageId}/reaction` con `{emoji}` (vacío quita). 200 con las reacciones del mensaje; 404 si no se ve; 422 `invalid_reaction` o `reaction_unavailable` con `reason` (`window_closed`, `too_old`, `not_sent`).
- Los mensajes que devuelve el hilo traen `reactions`: emoji, quién (`contact`, `business`, `user`), nombre y estado de envío (`pending`, `sent`, `failed` con motivo).
- Widget: `PUT /api/widget/v1/conversations/{id}/messages/{messageId}/reaction`, solo a mensajes de la empresa en sus conversaciones; el hilo del widget trae la reacción del visitante y la de la empresa (nunca las internas).
- Realtime: `conversation.message.reactions` con el mensaje y sus reacciones, al panel y (sin las internas) al visitante.
- Canales: el proveedor declara si envía y recibe reacciones; WhatsApp y Telegram parsean el evento `reaction` (que ya existe reservado) y suman el envío.

## 8. Datos
- Tabla `message_reactions`: `tenant_id`, `message_id` (FK compuesta con tenant, borrado en cascada), `conversation_id`, `actor` (`contact`, `business`, `user`), `user_id` (quién la puso, nulo para el contacto), `emoji`, `reacted_at`, y para la empresa `sent_emoji`, `delivery` (`pending`, `sent`, `failed`), `failure_code`, `updated_at`. Única por (`tenant_id`, `message_id`, `actor`, clave del agente para `user`). RLS por tenant.
- Sin retención propia: se va con el mensaje.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.21.0) | omni | Por qué cambia |
|---|---|---|---|
| Reacción del cliente en WhatsApp | Se descarta (`incoming_message_service_helpers.rb`) | Se guarda y se ve bajo el mensaje | El agente sabe que el cliente respondió |
| Reacción del agente | No existe | Una de la empresa por mensaje, con estado de envío | Responder sin escribir, como en el teléfono |
| Notas | Sin reacciones | Reacciones del equipo | Confirmar que se leyó sin otra nota |
| Widget web | Sin reacciones | En ambos sentidos | Mismo trato en todos los canales |

## 9. UX
- Hilo: chips con el emoji y el contador bajo el mensaje; al pasar el cursor, quién reaccionó. Botón de reacción visible al pasar el cursor o con el foco, con teclado (Tab, flechas, Enter, Escape).
- Estados: pendiente con opacidad baja; «No se pudo enviar» con el motivo; menú deshabilitado con el motivo cuando no se puede reaccionar.
- Notas y canales sin reacciones: el menú dice «Solo la ve tu equipo».
- Widget: el visitante reacciona a mensajes de la empresa con las mismas seis.
- Textos en es (referencia) y en.

## 10. Seguridad y privacidad
- El emoji es texto del proveedor: se valida y se muestra como texto, nunca como HTML.
- No se registra el emoji en los logs, solo el tipo de evento.
- Pruebas de aislamiento para los dos endpoints.

## 11. Observabilidad
- Contadores de reacciones recibidas, ignoradas por mensaje desconocido, enviadas y fallidas por proveedor.

## 12. Pruebas
- Dominio: validación de emoji (simples, tono, unidas, banderas, teclas, texto que no es emoji).
- Integración: reacción del agente en WhatsApp falso (envío, cambio, quitar, error `131009`, ventana cerrada), Telegram falso (`setMessageReaction`, `message_reaction`), widget, nota interna, varios agentes a la vez, reacción del cliente fuera de orden y repetida, que no reabre ni cambia la lista.
- Aislamiento: no se reacciona a mensajes de otra empresa.
- E2E: un agente reacciona a un mensaje del simulador de WhatsApp y ve la reacción del cliente.

## 13. Despliegue
- Migración nueva compatible hacia atrás. Telegram vuelve a registrar el webhook con `message_reaction` al rotar o reconectar; las conexiones existentes lo hacen en su próxima revisión de salud.

## 14. Preguntas abiertas
Ninguna: las decisiones están en §15.

## 15. Decisiones (aprobadas por la regla de avanzar sola, 2026-12-24)
1. Una reacción de la empresa por mensaje en canales que la envían, y una por agente en notas y canales sin reacciones. Así el cliente ve lo mismo que en su app y el equipo puede marcar notas.
2. Seis reacciones rápidas que Telegram admite, sin selector completo, por el límite de tamaño del panel.
3. Las reacciones no notifican, no reabren y no cuentan como respuesta. Evita ruido y métricas falsas.
4. En WhatsApp se respeta la ventana de 24 h y el límite de 30 días antes de enviar.
5. Telegram pide `message_reaction`; si Telegram no las entrega en chats privados, solo se pierde la entrada.
6. Las reacciones van en el hilo del widget y el visitante puede reaccionar a mensajes de la empresa.

## 16. Notas de implementación
- El tiempo real reutiliza `message.updated`: el panel y el widget vuelven a pedir el hilo. No hay evento nuevo.
- El trabajo `conversations.send_reaction` no es único: River deja un trabajo terminado en `running` un instante y un trabajo único descartaba el cambio hecho en ese momento. `SendReaction` vuelve a leer la fila bajo bloqueo, no envía si el emoji ya es el enviado y repite hasta cinco veces si cambió mientras se enviaba.
- Error de la API: `422 reaction_unavailable` con `meta.reason` (`window_closed`, `too_old`, `not_sent`, `own_message`) y `422 invalid_reaction` para un texto que no es un emoji.
- `ChannelFeatures` suma `reactions` y `reaction_max_age_days` (30 en WhatsApp, vacío en el resto): el panel decide con ellos si muestra el botón y por qué lo desactiva.
- Telegram: la revisión de salud vuelve a registrar el webhook cuando `getWebhookInfo` no incluye `message_reaction`, con el mismo secreto (§13).
- Meta falso: `POST /_fake/inbound` acepta `react_to` y `emoji` para probar en local (guía `docs/guides/reactions/README.md`).
