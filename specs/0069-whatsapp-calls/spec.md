# 0069 · Llamadas de WhatsApp

**Estado:** Approved · **Módulo dueño:** calls (nuevo) · **Fecha:** 2026-12-30

## 1. Problema
Muchos clientes prefieren llamar antes que escribir, sobre todo para algo urgente o difícil de explicar. Hoy una llamada de WhatsApp al número de la empresa no llega a omni: suena en el celular de alguien, nadie la ve en el historial del cliente y no queda registro de quién atendió.

El plan de ideas (`docs/plan/07_IDEAS_DESPUES_DEL_MVP.md`, punto 15) pide «Voz y llamadas: llamadas desde el panel (VoIP, SIP, llamadas de WhatsApp), grabación y desvío por horario». Diego lo eligió después de los cobros de Paraguay (2026-12-30). La [investigación](../../docs/research/chatwoot-voice-calls.md) resume cómo lo hace Chatwoot v4.21.0 y qué ofrece Meta.

## 2. Objetivos / No objetivos
**Objetivos (esta spec, en tres partes)**
1. **Llamadas entrantes de WhatsApp:** el cliente llama al número de WhatsApp de la empresa y suena en el panel de los agentes de la bandeja que aceptan llamadas. El primero que atiende habla desde el navegador; los demás dejan de sonar. Silenciar, cortar, duración en vivo, la llamada en el hilo, la lista **Llamadas**, aviso de llamada perdida y un WhatsApp opcional al cliente cuando nadie atendió. Las llamadas siguen el horario de la bandeja.
2. **Llamar al cliente:** botón **Llamar** en una conversación de WhatsApp. Si el cliente no dio permiso, omni manda el pedido de permiso de WhatsApp y llama cuando el cliente acepta. Teclado para marcar opciones (DTMF) y pedir permiso para devolver la llamada cuando el cliente llama.
3. **Grabación y transcripción:** grabar la llamada (apagado por defecto), guardarla en la conversación y transcribirla con la IA de la spec 0054.

**No objetivos**
- Números de teléfono comunes (Twilio, SIP, centrales): otra spec, porque piden una cuenta paga, un SDK nuevo o una central, y no se pueden probar sin ellas.
- Retener con música, transferir a otro agente y conferencias: WhatsApp las haría con un servidor de medios, que omni no tiene.
- Saludo grabado y buzón de voz: Meta tiene un buzón propio (`voicemail`) que se configura en Meta; se puede sumar después.
- Llamadas de video.
- Sonar de a un agente por vez: primero suena a todos a la vez.

## 3. Actores, tenant y permisos
- **Admin** (`inboxes.manage`): enciende las llamadas en la bandeja de WhatsApp y elige los ajustes.
- **Agente con acceso a la bandeja:** marca **Recibir llamadas** en su perfil, atiende, rechaza, corta y llama. Un agente que no ve la conversación (spec 0056, alcance de conversaciones) no suena ni puede llamar.
- **Cliente:** llama desde WhatsApp en su celular, acepta o rechaza el pedido de permiso.
- **Meta:** manda los webhooks `calls` y los mensajes `call_permission_reply`.
- Todo por empresa con RLS; el webhook llega por la dirección de la bandeja que ya existe (spec 0020).

## 4. Flujos
### Principal: llamada entrante
1. El admin abre **Ajustes → Bandejas → (WhatsApp) → Llamadas** y marca **Recibir llamadas de WhatsApp**. omni enciende las llamadas en Meta (`calling.status: ENABLED`) y suscribe el campo `calls`. Si Meta no lo deja (número sin el límite de 2.000 destinatarios, app sin el permiso), el interruptor vuelve atrás y dice lo que respondió Meta.
2. El cliente llama. Llega `connect` con la oferta SDP. omni guarda la llamada **Sonando**, busca o abre la conversación del contacto en esa bandeja y agrega «Llamada entrante» al hilo.
3. omni manda el aviso de llamada por el canal en tiempo real a cada agente de la bandeja que tiene **Recibir llamadas** marcado, está conectado y no está en otra llamada. Suena una melodía y se abre la ventana **Llamada de {nombre}** con **Atender** y **Rechazar**, sobre cualquier pantalla del panel.
4. El agente toca **Atender**. El navegador pide el micrófono, arma la respuesta SDP y la manda. omni marca la llamada **En curso** con ese agente solo si todavía estaba sonando; manda `pre_accept` y `accept` a Meta y avisa a los demás, que dejan de sonar («Atendió {agente}»).
5. La ventana muestra la duración, **Silenciar** y **Cortar**, y el nombre del cliente con un link a la conversación. La conversación queda asignada a ese agente si no tenía a nadie.
6. Cuando corta el agente, omni manda `terminate`. Cuando corta el cliente, llega `terminate`. omni guarda la duración y el hilo muestra «Llamada de 3 min 12 s, atendió {agente}».

### Alternativos y de fallo
- **Nadie atiende:** Meta corta a los 30 a 60 segundos y manda `terminate` sin duración. La llamada queda **Perdida**, el hilo dice «Llamada perdida» y los agentes que sonaron reciben un aviso de llamada perdida (spec 0030). Si la bandeja tiene **Mandar un WhatsApp cuando nadie atiende**, omni manda ese texto en la conversación, solo dentro de la ventana de 24 horas.
- **Nadie disponible:** si ningún agente puede sonar, omni la rechaza enseguida (`reject`), la marca **Perdida: nadie disponible** y sigue como arriba.
- **Rechazar:** el agente que rechaza deja de sonar; la llamada sigue sonando a los demás. Si todos rechazan, omni manda `reject` y queda **Perdida: rechazada**.
- **Dos agentes atienden a la vez:** el segundo recibe 409 `call_taken` y la ventana dice «Atendió {agente}».
- **El agente atiende pero Meta rechaza el `accept`** (llamada ya cortada, SDP inválido): la llamada queda **Fallida**, el navegador suelta el micrófono y dice «No se pudo conectar la llamada».
- **Sin micrófono o permiso del navegador denegado:** **Atender** dice «Permite el micrófono para atender» y la llamada sigue sonando a los demás.
- **Fuera de horario:** si la bandeja tiene **Usar el horario de la bandeja** y horario de atención (spec 0031), omni manda ese horario a Meta (`call_hours`): Meta no pasa la llamada y le muestra al cliente cuándo puede llamar. Si una llamada llega igual fuera de hora (los celulares pueden tardar en ver el cambio), omni la rechaza y la marca **Perdida: fuera de horario**.
- **La pestaña se cierra durante la llamada:** el medio se corta; omni recibe el `terminate` de Meta. Si el agente no vuelve en 30 segundos (sin señal de presencia), omni manda `terminate` para que Meta no siga cobrando ni sonando.
- **Llamadas apagadas en la bandeja:** omni rechaza toda llamada que llegue y no suena a nadie.

### Parte 2: llamar al cliente
1. En una conversación de WhatsApp de una bandeja con llamadas, el agente toca **Llamar** (o `Alt` + `L`).
2. omni consulta el permiso del cliente en Meta. Sin permiso, ofrece **Pedir permiso para llamar**, que manda el mensaje interactivo de WhatsApp con el texto de la bandeja («¿Podemos llamarte por WhatsApp?»). El hilo lo muestra y el botón dice «Esperando que {nombre} acepte».
3. Cuando el cliente acepta, el hilo dice «{nombre} aceptó que lo llamen (hasta el 6 de enero)» y el agente que pidió recibe un aviso.
4. Con permiso, **Llamar** arma la oferta en el navegador y omni la manda a Meta (`connect`). La ventana dice «Llamando…». Llega la respuesta SDP por webhook y omni se la pasa al navegador de ese agente; el cliente atiende y empieza la duración.
5. Si el cliente no atiende o rechaza, la llamada queda **Sin respuesta** o **Rechazada por el cliente**.
6. **Teclado:** durante una llamada, el agente marca números (para un menú del otro lado) con tonos DTMF.
7. **Pedir permiso al llamar:** si la bandeja tiene **Pedir permiso para devolver la llamada**, WhatsApp le pregunta al cliente después de llamar si la empresa puede devolverle la llamada.

### Parte 3: grabación y transcripción
1. Con **Grabar llamadas** marcado en la bandeja, la ventana muestra «Grabando» desde que se atiende. El navegador mezcla las dos voces y sube la grabación por partes mientras dura la llamada.
2. Al terminar, omni junta las partes en un audio OGG y lo agrega a la llamada y al hilo. Si la pestaña se cerró, lo que se subió hasta ahí se guarda igual.
3. Con **Transcribir las grabaciones** y la IA con transcripción (spec 0054), la transcripción aparece bajo la llamada con **Ver más**, y entra en la búsqueda y en el contexto de la IA.

## 5. Reglas de negocio e invariantes
- Una llamada tiene un solo agente que atendió, y una vez **En curso** no vuelve a **Sonando**.
- Un agente está en a lo sumo una llamada **Sonando o En curso** atendida por él. Mientras está en una, no le suena otra.
- Solo suenan agentes con acceso a la bandeja y a la conversación, **Recibir llamadas** marcado y presencia de los últimos 60 segundos.
- Estados: `ringing`, `in_progress`, `completed`, `missed`, `rejected`, `failed`, `no_answer`. Los cuatro últimos y `completed` son finales y no cambian.
- El motivo de una perdida: `nobody_answered`, `nobody_available`, `rejected`, `outside_hours`, `calls_off`.
- La oferta SDP de una llamada entrante se guarda hasta que se atiende o termina, y se borra en ese momento: omni no guarda el medio ni las claves de la sesión.
- El WhatsApp de llamada perdida sale una vez por llamada y solo dentro de la ventana de 24 horas.
- El permiso de llamar es por contacto y bandeja: `none`, `requested`, `temporary` (con fecha de fin) o `permanent`. Lo que manda es lo que dice Meta; omni guarda el último estado para mostrarlo.
- Grabar está apagado por defecto. La bandeja muestra que la empresa debe avisarle al cliente que la llamada se graba.

## 6. Concurrencia e idempotencia
- **Atender a la vez:** `UPDATE calls SET status = 'in_progress', accepted_by = $agente WHERE id = $id AND status = 'ringing'`. El que no actualiza una fila recibe 409 `call_taken`. omni llama a Meta después de ganar la fila; si Meta falla, la llamada pasa a `failed`.
- **Agente en dos llamadas:** índice único parcial sobre (tenant, accepted_by) donde `status = 'in_progress'`.
- **Webhooks repetidos o fuera de orden:** la llamada es única por (bandeja, id de Meta). Un `connect` repetido no crea otra; un `terminate` de una llamada que ya terminó no cambia nada; un `terminate` que llega antes que el `connect` crea la llamada ya terminada.
- **Rechazar todos:** cada rechazo se guarda en `call_rings`; el último que deja la llamada sin nadie sonando manda `reject` con `UPDATE … WHERE status = 'ringing'`.
- **WhatsApp de llamada perdida:** un trabajo por llamada con clave única; repetirlo no manda otro mensaje.
- **Corte por pestaña perdida:** un trabajo cada 15 segundos busca llamadas `in_progress` cuyo agente no tiene presencia hace 30 segundos, con `FOR UPDATE SKIP LOCKED`.
- **Pedir permiso dos veces:** omni no manda otro pedido si hay uno de las últimas 24 horas (Meta deja 1 por día y 2 por semana).

## 7. Contratos
**API del panel**
- `GET /api/v1/calls?direction=&status=&inbox_id=&agent_id=&cursor=`: la lista, con contacto, conversación, agente, duración y grabación.
- `GET /api/v1/calls/{id}`: la llamada; mientras suena trae `sdp_offer` para el agente que puede atender.
- `GET /api/v1/calls/ringing`: las que le suenan al agente (para abrir el panel en medio de un timbre).
- `POST /api/v1/calls/{id}/accept` `{sdp_answer}` → 200 o 409 `call_taken` / `call_ended`, 422 `invalid_sdp`, 502 `provider_failed`.
- `POST /api/v1/calls/{id}/reject` → 204.
- `POST /api/v1/calls/{id}/end` → 204.
- `POST /api/v1/conversations/{id}/calls` `{sdp_offer}` → 201 (parte 2), o 409 `call_permission_needed`, 409 `agent_busy`, 422 `calls_off`.
- `POST /api/v1/conversations/{id}/call-permission` → 202, 409 `permission_recently_requested` (parte 2).
- `GET`/`PUT /api/v1/inboxes/{id}/call-settings`: `enabled`, `missed_message` (texto o vacío), `use_inbox_hours`, `callback_permission`, `permission_text`, `record`, `transcribe`, `version`. 422 `provider_rejected` con el texto de Meta.
- `PUT /api/v1/me/call-availability` `{accepts_calls}`.
- Partes de la grabación: `POST /api/v1/calls/{id}/recording/{n}` (cuerpo binario, hasta 1 MB por parte) y `POST /api/v1/calls/{id}/recording/finish` (parte 3).

**Webhook de Meta:** el de la bandeja de WhatsApp de la spec 0020, con el campo `calls` (`connect`, `terminate`, `statuses`) y el mensaje interactivo `call_permission_reply`.

**Tiempo real (por persona):** `call.ringing` {call_id, contacto, bandeja, conversación}, `call.taken` {call_id, agente}, `call.answer` {call_id, sdp_answer} (parte 2, solo al agente que llamó), `call.ended` {call_id, estado, motivo, duración}. **Por conversación:** `call.updated`.

**Webhooks salientes (spec 0043):** `call.started`, `call.ended`, `call.missed`, sin la oferta SDP.

## 8. Datos
- `calls`: tenant, id, bandeja, conversación, contacto, `provider` (`whatsapp`), `provider_call_id`, `direction` (`inbound`/`outbound`), `status`, `end_reason`, `started_by` (agente que llamó), `accepted_by`, `ringing_at`, `answered_at`, `ended_at`, `duration_seconds`, `sdp_offer` (se borra al atender o terminar), `recording_attachment_id`, `transcript`, `created_at`. Únicos: (tenant, bandeja, provider_call_id) y (tenant, accepted_by) donde `status = 'in_progress'`. Índices por (tenant, created_at), (tenant, conversación) y parcial por `status = 'ringing'`.
- `call_rings`: tenant, llamada, agente, `rang_at`, `rejected_at`: a quién le sonó y quién rechazó.
- `inbox_call_settings`: tenant, bandeja (PK), `enabled`, `missed_message`, `use_inbox_hours`, `callback_permission`, `permission_text`, `record`, `transcribe`, `version`.
- `contact_call_permissions` (parte 2): tenant, contacto, bandeja, `status`, `expires_at`, `requested_at`, `updated_at`.
- `call_recording_parts` (parte 3): tenant, llamada, número, tamaño, clave en el almacenamiento.
- `memberships.accepts_calls` boolean, por defecto `false`.
- Los eventos del hilo usan los eventos de conversación existentes (`call_started`, `call_ended`, `call_missed`, `call_permission`).
- Retención: las llamadas siguen a la conversación; la grabación es un adjunto y sigue sus reglas (spec 0029).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (v4.21.0) | omni | Por qué cambia |
|---|---|---|---|
| Llamada | `calls` con `ring_state` jsonb | `calls` + `call_rings` | A quién sonó y quién rechazó quedan en filas, sin carreras sobre un jsonb |
| Estado en el navegador | junta el webhook y el mensaje del hilo (`pendingStatuses`) | solo el servidor decide y avisa | Evita estados viejos que pisan a los nuevos |
| Atender | error si otro atendió (`CallAlreadyAccepted`) | `UPDATE … WHERE status = 'ringing'` y 409 | Lo mismo, garantizado por la base |
| Grabación de WhatsApp | en memoria de la pestaña hasta el final | partes subidas mientras dura | Cerrar la pestaña no la pierde |
| Proveedores | Twilio y WhatsApp | WhatsApp primero | No pide comprar un número ni un SDK; Twilio y SIP van en otra spec |

## 9. UX
- **Ventana de llamada:** flotante abajo a la derecha, sobre cualquier pantalla. Sonando: nombre o número, bandeja, **Atender** (verde, `Alt` + `Enter`) y **Rechazar**. En curso: duración, **Silenciar** (`Alt` + `M`), **Teclado** (parte 2), **Cortar**, **Ir a la conversación**. Varias que suenan se apilan. Accesible con lector de pantalla («Llamada entrante de Ana») y sin depender solo del color.
- **Hilo:** tarjeta de la llamada con icono, dirección, estado, duración, agente y, en la parte 3, el reproductor y la transcripción. **Devolver la llamada** en una perdida (parte 2).
- **Llamadas** en la barra de secciones: lista con **Todas, Perdidas, Entrantes, Salientes**, filtro por bandeja y agente, vacía con «Todavía no hay llamadas».
- **Ajustes de la bandeja → Llamadas:** los ajustes de la sección 7, cada uno con su ayuda, y un aviso cuando falta el horario de la bandeja.
- **Perfil y menú del usuario:** **Recibir llamadas** con el estado del micrófono (permitido, bloqueado, sin pedir) y un botón para probarlo.
- **Melodía:** suena mientras hay una llamada entrante, respeta el volumen de avisos de la spec 0030 y se puede silenciar.
- Textos en español con tú; ningún texto en los componentes.

## 10. Observabilidad y auditoría
- Métricas: llamadas por estado y dirección, tiempo hasta atender, duración, errores de Meta por código.
- Logs con el id de la llamada y de la bandeja, nunca la oferta SDP ni el número del cliente.
- Auditoría (spec 0050): encender o apagar las llamadas y cambiar los ajustes de la bandeja.

## 11. Tests
- Dominio: transiciones de estado, motivo de perdida, quién puede sonar, horario.
- Integración contra el Meta falso: llamada entrante atendida, perdida, rechazada por todos, nadie disponible, fuera de horario, `terminate` repetido o antes del `connect`, WhatsApp de perdida una vez y solo en la ventana.
- Concurrencia: dos agentes atienden a la vez (uno gana), un agente no queda en dos llamadas.
- Aislamiento: las tablas nuevas con su semilla y las rutas nuevas en la lista.
- Web: ventana de llamada (sonando, en curso, tomada por otro), ajustes de la bandeja, lista de llamadas.
- E2E con el celular de prueba y el micrófono falso de Chromium: llamar, atender, hablar (el audio llega), cortar.

## 12. Criterios de aceptación
- [ ] Dada una bandeja con llamadas y dos agentes con **Recibir llamadas**, cuando el cliente llama, entonces suena a los dos y el hilo dice «Llamada entrante».
- [ ] Dado que un agente atiende, entonces el otro deja de sonar, la llamada queda **En curso** y se oyen las dos voces.
- [ ] Dado que los dos tocan **Atender** a la vez, entonces uno habla y el otro ve «Atendió {agente}».
- [ ] Dado que nadie atiende, entonces queda **Perdida**, los agentes reciben el aviso y, si está marcado, el cliente recibe el WhatsApp de llamada perdida.
- [ ] Dado que ningún agente acepta llamadas, entonces omni la rechaza enseguida y queda **Perdida: nadie disponible**.
- [ ] Dado el horario de la bandeja aplicado, cuando llega una llamada fuera de hora, entonces queda **Perdida: fuera de horario**.
- [ ] Dada una llamada en curso, cuando el agente corta, entonces omni manda `terminate` y el hilo muestra la duración.
- [ ] (Parte 2) Dado un cliente sin permiso, cuando el agente toca **Llamar**, entonces se manda el pedido de permiso y, cuando acepta, se puede llamar.
- [ ] (Parte 3) Dada la grabación encendida, cuando termina la llamada, entonces el audio queda en el hilo aunque la pestaña se haya cerrado durante la llamada.

## 13. Rollout
- Sin feature flag: las llamadas están apagadas en cada bandeja hasta que el admin las enciende, y ningún agente acepta llamadas hasta que lo marca.
- Cuatro PR: esta spec (solo documentación), la parte 1, la parte 2 y la parte 3.
- El Meta falso de WhatsApp (`make whatsapp-fake`) suma un **celular de prueba** en el navegador que llama, atiende y habla por WebRTC, para probar en local sin Meta.
- Variable opcional `WEBRTC_ICE_SERVERS` (STUN o TURN en JSON) por si la red de la empresa no deja conectar directo con Meta.

## 14. Clarificaciones
Decididas por mí el 2026-12-30 con la regla de Diego «Continúa automáticamente» (2026-12-24):
- P: ¿WhatsApp, Twilio o SIP primero? → R: WhatsApp. Usa la bandeja que ya existe, la llamada del cliente es gratis, funciona en Paraguay y no pide servidor de medios ni SDK nuevo. Twilio y SIP van en otra spec.
- P: ¿Sonar a todos o de a uno? → R: a todos a la vez. Es lo más simple de entender y con equipos chicos atiende antes; de a uno puede sumarse después.
- P: ¿Asignar la conversación al que atiende? → R: sí, si no tenía a nadie. Si ya tenía asignado a otro, no cambia.
- P: ¿Grabar por defecto? → R: no. Grabar una llamada puede pedir avisar al cliente según el país; la empresa decide y omni le recuerda avisar.
- P: ¿Guardar la oferta SDP? → R: solo mientras suena, para que el agente que abre el panel en medio del timbre pueda atender; se borra al atender o terminar.
- P: ¿Cortar si el agente pierde la pestaña? → R: sí, a los 30 segundos sin presencia, para que el cliente no quede hablando solo.

## 15. Preguntas abiertas
- Con una cuenta real: confirmar que un navegador detrás de NAT conecta con Meta sin TURN (Meta publica sus candidatos), y si hace falta STUN.
- Confirmar el campo exacto de `call_permission_reply` cuando llega por la llamada del cliente (permiso para devolver la llamada).

## 16. Notas de implementación

Parte 1 (llamadas entrantes), en el PR de `feat/0069-whatsapp-calls`:

- **Recibir llamadas** vive en su propia tabla `agent_call_settings` (tenant, persona) en lugar de una columna en `memberships`: así el módulo de llamadas no toca la tabla de membresías y la preferencia se borra con la persona.
- `calls` no guarda `contact_id`: el contacto sale de la conversación, que ya lo tiene, y un contacto fusionado (spec 0037) no deja llamadas apuntando al viejo.
- En lugar de `GET /calls/ringing` hay `GET /calls/live`: las que le suenan a la persona **y** la que está atendiendo, para que la ventana se arme en una sola lectura al abrir o recargar el panel.
- El evento en tiempo real es `calls.changed` por persona, sin datos de la llamada; la ventana vuelve a leer `/calls/live`. Las páginas sin bandeja abierta leen cada 15 segundos.
- Estar en línea es la presencia de la spec 0027 (la bandeja abierta en alguna pestaña en los últimos 90 segundos). La misma presencia decide `agent_lost`: si quien atendió deja de estar en línea, el barrido termina la llamada en Meta. Mientras la persona está en una llamada, cada lectura de `/calls/live` (cada 15 segundos, también con la pestaña en segundo plano) la mantiene presente, así puede atender e ir a otra página sin que se corte.
- El alcance de conversaciones de la spec 0056 se aplica al leer (`CanSee`): la lista y la ventana solo muestran llamadas de conversaciones que la persona puede ver. El timbre todavía se reparte a los miembros de la bandeja sin mirar el alcance, así que con un rol de alcance reducido la llamada puede esperar hasta el límite de 90 segundos antes de quedar perdida.
- Un administrador puede colgar cualquier llamada en curso (`POST /calls/{id}/end`), para liberar una que quedó abierta.
- Quedan para después: avisos por correo y push de llamadas perdidas, eventos de llamadas en los webhooks salientes (spec 0043) y atajos de teclado para atender y colgar.
- Para probar: [guía de llamadas](../../docs/guides/channels/WHATSAPP_CALLS.md), con el celular de prueba en `http://127.0.0.1:9099/phone`.

Parte 2 (llamar al cliente), en el PR de `feat/0069-outbound-calls`:

- El permiso vive en `contact_call_permissions` (tenant, bandeja, contacto): `none`, `requested`, `temporary`, `permanent` o `rejected`, con hasta cuándo dura y quién lo pidió. Meta es la fuente de verdad: `GET /conversations/{id}/call-permission` lo lee en Meta (`call_permissions`) y guarda lo que dice; si Meta no responde, muestra lo último que omni vio. La lectura solo va a Meta si la bandeja tiene las llamadas activadas.
- La solicitud de permiso es el mensaje interactivo `call_permission_request` de WhatsApp con el texto de la bandeja (vacío usa el de WhatsApp). omni la deja pedir una vez cada 24 horas por contacto y bandeja, con un bloqueo de la fila para que dos personas no la pidan a la vez; si Meta no la envía, la fila vuelve a como estaba y se puede pedir otra vez. Meta además limita a 2 por semana.
- La respuesta del cliente llega como mensaje (`interactive.call_permission_reply`) y se guarda como línea del hilo `call_permission`, no como mensaje. Un permiso temporal sin fecha dura 7 días, como dice Meta.
- `POST /conversations/{id}/calls` manda la oferta del navegador a Meta (`action: connect`) antes de guardar la llamada; si Meta responde 138006 (sin permiso) no se guarda nada y la respuesta es `call_permission_needed`. La respuesta del teléfono llega en el webhook `connect` y la ve solo quien llamó, en `sdp_answer` de `/calls/live`. Si ese webhook llega antes de que omni guarde la llamada, el recibo se vuelve a intentar durante 2 minutos.
- `ACCEPTED` pasa la llamada a en curso con quien llamó como `accepted_by`; `REJECTED` la termina como rechazada por el cliente; un `terminate` sin atender la deja `no_answer`. Si suena más de 90 segundos, el barrido la termina y cuelga en Meta. Quien llamó puede cancelarla mientras suena (`reason: cancelled`).
- Una persona tiene a lo sumo una llamada a la vez, entrante o saliente: un índice único en las salientes que suenan y la lectura de ocupados lo aseguran.
- El teclado de tonos es del navegador (`RTCDTMFSender`, RFC 4733): omni no participa.
- `call_ended` lleva un quinto campo con la dirección, para que el hilo diga «Hablaste 0:30 con el cliente» en una llamada saliente.
- Pedir permiso y llamar requieren `conversations.write`.
- Atajo: Alt+L llama desde la conversación abierta cuando el cliente ya dio permiso.

Parte 3 (grabación y transcripción), en el PR de `feat/0069-call-recording`:

- El audio queda como **nota de omni** («Llamadas») en la conversación, con el archivo como adjunto subido por quien atendió, en lugar de un campo de la llamada. Así se ve, se descarga y se borra como cualquier adjunto (spec 0029), y la transcripción es la lectura de IA de ese audio (spec 0054): aparece junto al audio, entra en la búsqueda y en el contexto de la IA sin código nuevo. Por eso `calls` no tiene `recording_attachment_id` ni `transcript`: tiene `record` (la bandeja grababa al atender), `recording_state` (`recording`, `finishing`, `done`, `empty`, `failed`), `recording_type` y `recording_bytes`.
- El formato es el que graba el navegador: WebM con Opus en Chrome y Edge (archivo `.weba`, que omni toma como audio y no como video) y Ogg en Firefox. Las partes de `MediaRecorder` puestas en orden forman un archivo válido, así que unirlas es concatenarlas, sin recodificar.
- Las partes se guardan en la tabla `call_recording_parts` (bytea, hasta 1 MB cada una) y no en el almacenamiento S3: viven unos minutos, se borran al unirlas y así no hay objetos sueltos si algo falla. El total no pasa del tamaño máximo de adjuntos.
- La ruta es `POST /api/v1/calls/{id}/recording/parts/{n}?type=audio/webm|audio/ogg` (cuerpo `application/octet-stream`). Solo quien atendió puede mandar partes (a los demás, 404), mientras dura la llamada y hasta 2 minutos después. Una parte repetida se guarda una vez.
- `POST /calls/{id}/recording/finish` pasa la grabación a `finishing` y encola `calls.recording`. Si el navegador nunca lo dice (pestaña cerrada), el barrido lo hace 2 minutos después de colgar. El trabajo guarda el archivo fuera de la transacción y después, en una sola, agrega la nota (con id de cliente `call-recording-<llamada>`, así un reintento no la duplica), pide la transcripción si la bandeja la pide y la IA tiene modelo de transcripción, marca `done` y borra las partes.
- La ventana mezcla el micrófono y la voz del cliente con Web Audio y graba con partes cada 5 segundos. Si el navegador no puede grabar, la ventana lo dice y la llamada sigue sin grabación.
- Para probar: [guía de llamadas](../../docs/guides/channels/WHATSAPP_CALLS.md), Paso 0c.
