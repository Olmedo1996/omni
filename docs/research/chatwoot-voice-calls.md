# Llamadas y voz: Chatwoot v4.21.0 y la API de llamadas de WhatsApp

Fuentes: el código abierto de Chatwoot v4.21.0 fuera de `enterprise/` (rutas, esquema, textos y la parte del navegador en `app/javascript`), y la documentación de Meta de la API de llamadas de WhatsApp Cloud ([resumen](https://developers.facebook.com/documentation/business-messaging/whatsapp/calling), [llamadas que inicia el cliente](https://developers.facebook.com/documentation/business-messaging/whatsapp/calling/user-initiated-calls), [llamadas que inicia la empresa](https://developers.facebook.com/documentation/business-messaging/whatsapp/calling/business-initiated-calls), [permisos](https://developers.facebook.com/documentation/business-messaging/whatsapp/calling/user-call-permissions/), [ajustes](https://developers.facebook.com/documentation/business-messaging/whatsapp/calling/call-settings/)). La lógica de llamadas de Chatwoot (`Voice::…`, el reparto de timbres, las grabaciones) está en `enterprise/` y no la leí: lo que sigue sale de lo que se ve desde afuera.

## Qué tiene Chatwoot

Dos proveedores, los dos detrás del permiso de cuenta `channel_voice`:

- **Twilio Voice:** un canal «Voz» con un número de teléfono de Twilio (Account SID, Auth Token, API Key SID y secreto). El agente habla desde el navegador con el SDK de Twilio; Twilio llama a las direcciones `/twilio/voice/call`, `wait`, `resume`, `status`, `conference_status` y `recording_status`. Las llamadas son conferencias de Twilio, así que hay espera con música, retener y teclado.
- **Llamadas de WhatsApp:** en una bandeja de WhatsApp Cloud conectada por el registro integrado. El navegador del agente habla WebRTC directo con Meta: Chatwoot recibe la oferta SDP en el webhook `calls`, el navegador arma la respuesta y Chatwoot la manda a Meta (`WhatsappCallsAPI.accept`). Para llamar, el navegador arma la oferta y Chatwoot la manda con `initiate`.

### Datos
Una tabla `calls` por cuenta: bandeja, conversación, contacto, mensaje del hilo, agente que atendió, id del proveedor (único por proveedor), dirección, estado (`ringing`, `in-progress`, `completed`, `no-answer`, `failed`, `rejected`), inicio, duración en segundos, motivo de fin, transcripción, `ring_state` (a quién está sonando) y `meta`. La llamada se muestra en el hilo como un mensaje propio con su tarjeta.

### Pantallas y textos
- **Ajustes de la bandeja → Llamadas:** encender las llamadas; **Aceptar llamadas entrantes** (apagarlo deja de sonar sin desconectar el número); saludo que escucha el cliente (solo Twilio); **Sonar a todos a la vez** o **de a uno** (empieza por el que lleva más tiempo libre y suma otro cada tantos segundos); **Sonar primero a quien tiene asignada la conversación**; nunca suena a quien está en una llamada, en cierre o sin aceptar llamadas.
- **Si nadie atiende:** esperar N segundos y cortar con un mensaje (Twilio) o mandar un WhatsApp «Perdón, no pudimos atenderte; escríbenos acá» dentro de la ventana de 24 horas.
- **Fuera de horario:** usa el horario de la bandeja; en WhatsApp lo aplica en Meta (`call_hours`), y avisa si las horas de Meta y de la bandeja no coinciden.
- **Después de la llamada:** tiempo de cierre (el agente no suena mientras tanto; resolver la conversación lo termina), grabar llamadas, transcribir la grabación con IA.
- **Llamar a clientes (WhatsApp):** pedir permiso para devolver la llamada después de que el cliente llama (`callback_permission_status`), y el texto del pedido de permiso que se manda cuando el agente llama a alguien que no dio permiso.
- **Barra lateral → Llamadas:** lista con filtros (perdidas, entrantes, salientes), duración, quién atendió y la grabación.
- **Perfil:** **Recibir llamadas** (en web y celular) y avisos por correo y push de llamadas perdidas.
- **Ventana de llamada:** entrante con **Rechazar** o **Atender**; en curso con silenciar, teclado, retener (Twilio), cortar, ir a la conversación; «Se atiende en otra pestaña»; error 409 «ya atendió {agente}».
- **Hilo:** «Llamada entrante», «Llamada perdida: nadie atendió / rechazada por {agente} / fuera de horario / nadie conectado», «Atendió {agente}», **Devolver la llamada**, y la transcripción con «Ver más».

### Errores que se ven en el código abierto
- El estado llega por dos caminos (el webhook y el mensaje del hilo), y el navegador junta los dos porque a veces el estado llega antes que la llamada (`pendingStatuses`).
- La grabación de WhatsApp vive en la memoria de la pestaña hasta que termina la llamada: si la pestaña se cierra antes, se pierde.

## Qué dice Meta de las llamadas de WhatsApp

- **Requisitos:** número en Cloud API, la app suscrita al campo `calls` del webhook, límite de mensajes de al menos 2.000 destinatarios por día, y las llamadas encendidas en `POST /<PHONE_NUMBER_ID>/settings` (`calling.status: ENABLED`).
- **Llamada del cliente:** llega un webhook `calls[]` con `event: connect`, el `id` de la llamada (`wacid…`), `from`, `to`, `direction: USER_INITIATED` y `session.sdp` (oferta). La empresa contesta con `POST /<PHONE_NUMBER_ID>/calls` y `action`: `pre_accept` (con la respuesta SDP, recomendado), `accept` (la misma respuesta), `reject` o `terminate`. Hay entre 30 y 60 segundos para atender o rechazar; si no, el cliente ve «No atendió» y llega un `terminate`.
- **Fin:** el webhook `event: terminate` trae `status` `COMPLETED` (también si nadie atendió) o `FAILED`, y `start_time`, `end_time` y `duration` solo si se atendió. Cuando corta la empresa hay que mandar `terminate` aunque el medio ya se haya cortado.
- **Llamada de la empresa:** `POST /<PHONE_NUMBER_ID>/calls` con `action: connect`, `to` y la oferta SDP; la respuesta SDP llega por webhook `connect` con `direction: BUSINESS_INITIATED`, y los estados `RINGING`, `ACCEPTED` y `REJECTED` por `statuses`. No está disponible si el número de la empresa es de Estados Unidos, Canadá, Egipto, Vietnam o Nigeria. Hasta 10.000 llamadas nuevas por día y número, y 100 llamadas conectadas por día por número.
- **Permiso:** sin permiso del cliente la llamada falla con el error `138006`. El permiso se pide con un mensaje interactivo `call_permission_request` (dentro de la ventana de 24 horas) o una plantilla; como máximo 1 pedido por día y 2 por semana por cliente. El cliente responde con `call_permission_reply` (`accept` o `reject`, `is_permanent`, `expiration_timestamp`). El permiso temporal dura 7 días; el permanente hasta que el cliente lo saque. También lo da `callback_permission_status` cuando el cliente llama. Con 4 llamadas sin atender seguidas Meta lo revoca. `GET /<PHONE_NUMBER_ID>/call_permissions?user_wa_id=…` dice el estado y si se puede llamar o pedir permiso.
- **Medio:** WebRTC según RFC 8866, Opus siempre; DTMF por RFC 4733 a 8000 Hz. No hace falta un servidor de medios: el navegador del agente puede ser el otro extremo.
- **Horario:** `calling.call_hours` (zona horaria, hasta 2 franjas por día, feriados) hace que Meta no pase llamadas fuera de hora y le muestre al cliente cuándo puede llamar. Los cambios pueden tardar hasta 7 días en verse en algunos celulares.
- **Costo:** la llamada que inicia el cliente es gratis; la de la empresa la cobra Meta por minuto según el país.

## Qué conviene para omni

- Empezar por **las llamadas de WhatsApp**: usan la bandeja de WhatsApp que ya existe, no piden comprar un número ni un servidor de medios, y la llamada del cliente es gratis. Sirven en Paraguay, que no está en la lista de países sin llamadas de la empresa.
- Probar sin Meta con un **celular de prueba en el navegador**: el Meta falso sirve una página que hace de cliente con su propio WebRTC, así las dos pestañas hablan de verdad en la misma máquina. Las pruebas de punta a punta usan el micrófono falso de Chromium.
- Dejar **números de teléfono (Twilio o SIP)** para una spec aparte: piden una cuenta paga, un SDK nuevo en el navegador o una central SIP, y son lo más difícil de probar.
- Guardar el estado de la llamada solo en el servidor y mandarlo por el canal en tiempo real que ya existe, en lugar de juntar dos caminos en el navegador.
- Subir la grabación por partes mientras dura la llamada, así cerrar la pestaña no la pierde.
