# 0064 · Agente de IA con memoria y acciones

**Estado:** Approved · **Módulo dueño:** ai (con contacts, conversations y attributes) · **Fecha:** 2026-12-28

## 1. Problema
El asistente de la spec 0048 contesta con la base de conocimiento y pasa la conversación a una persona, pero cada conversación empieza de cero: no recuerda que el cliente ya dijo su plan, su ciudad o el problema de la semana pasada, y no puede hacer nada más que contestar o traspasar. Para consultar un pedido, un stock o un turno, o para dejar la conversación etiquetada y con la nota lista para el equipo, hoy siempre hace falta una persona. Es el punto 11 del plan 07 ([ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md)). Chatwoot lo resuelve con las memorias y las herramientas de Captain, que son de pago y, según su propia guía, no usan las memorias al contestar y dejan la confirmación de una acción en manos del modelo ([investigación](../../docs/research/chatwoot-ai-agent-memory-actions.md)).

## 2. Objetivos / No objetivos
**Objetivos**
- **Memoria**: la IA guarda datos útiles del cliente al terminar una conversación y los usa en la siguiente; el equipo los ve, corrige, agrega y borra.
- **Contexto del contacto**: el asistente lee el nombre del cliente y los atributos que el admin elige.
- **Acciones incluidas**: etiquetar, cambiar la prioridad, guardar datos del contacto o de la conversación, pasar a un equipo, dejar una nota al equipo y resolver, cada una encendida por el admin.
- **Acciones externas**: llamadas HTTP a sistemas de la empresa (consultar un pedido, ver stock, agendar), con la identidad del cliente puesta por omni y confirmación del cliente con botones antes de cualquier cambio.
- Todo queda en la línea de tiempo y en el chat de prueba, con costo, y nunca deja al cliente sin respuesta en silencio.

**No objetivos (esta spec)**
- Escenarios con pasos dentro del asistente: para eso está el constructor de flujos (spec 0063), cuyo bloque «Pasar al asistente de IA» usa este mismo asistente con sus acciones.
- Métodos PUT, PATCH y DELETE en las acciones externas: GET lee y POST cambia.
- Memorias compartidas entre contactos o de la empresa (eso es la base de conocimiento).
- Código de verificación por correo como el de Captain: la identidad sale del canal (§5.4).

## 3. Actores, tenant y permisos
- **Admin** (`ai.manage`): enciende la memoria y las acciones, crea las acciones externas y ve si tienen credenciales (nunca su valor después de guardarlas).
- **Agente con acceso a la conversación o al contacto**: ve, edita, agrega y borra las memorias del contacto (`contacts.manage`, el mismo permiso de las notas del contacto); ve en la línea de tiempo qué hizo la IA.
- Todo vive por empresa (RLS). Las memorias son datos del contacto: se van con su borrado definitivo y se mueven con la unión de contactos (spec 0037).

## 4. Flujos
### 4.1 Memoria
1. El admin abre **Ajustes → IA → Asistente → Memoria** y elige **de qué conversaciones aprende**: ninguna (por defecto), las que atendió la IA o todas. Puede escribir qué no recordar, además de lo que omni nunca guarda.
2. Al **resolver** una conversación elegida, un job lee sus mensajes públicos y las memorias que ya tiene el contacto, y el modelo devuelve qué agregar, qué cambiar y qué quitar (por ejemplo «Usa el plan Pro», «Prefiere que le escriban por la tarde», «Tuvo un problema con la factura de noviembre»).
3. En la conversación siguiente, el asistente recibe esas memorias como datos del cliente, igual que el nombre y los atributos elegidos.
4. En el panel del contacto y de la conversación aparece **Lo que recuerda la IA**: cada memoria con su fecha y su origen (IA o la persona que la escribió), con **Editar**, **Borrar** y **Agregar**.

### 4.2 Acciones incluidas
1. En **Ajustes → IA → Asistente → Acciones**, el admin enciende las que quiere. Cada una pide lo mínimo:
   - **Etiquetar**: qué etiquetas puede poner.
   - **Cambiar la prioridad**.
   - **Guardar datos del contacto**: nombre, correo o teléfono que el cliente da (con la misma validación del formulario del contacto).
   - **Guardar un atributo de la conversación**: qué atributos puede llenar (spec 0038).
   - **Pasar a un equipo**: qué equipos y cuándo usar cada uno (una frase por equipo).
   - **Resolver**: cuando el cliente dice que ya está resuelto; con el mensaje de despedida.
   - **Nota al equipo**: al pasar la conversación, una nota interna con lo que el cliente necesita y lo que ya se intentó. Encendida por defecto.
2. En cada turno el modelo devuelve la respuesta y, si corresponde, las acciones. omni comprueba cada acción contra lo permitido antes de hacerla.
3. La línea de tiempo dice qué hizo: «La IA puso la etiqueta *facturación*», «La IA pasó la conversación a Ventas», con lo que no se pudo y por qué.

### 4.3 Acciones externas
1. En **Ajustes → IA → Acciones externas → Nueva**, el admin pone: nombre, **cuándo usarla** (la descripción que lee el modelo), método GET o POST, URL HTTPS con `{{variables}}`, autenticación (ninguna, Bearer, clave en un encabezado o usuario y contraseña), hasta 8 encabezados fijos, los **datos que pide al cliente** (nombre, tipo texto, número o sí/no, descripción, obligatorio), la **identidad** que necesita (ninguna, teléfono o identificador del cliente), el cuerpo para POST y **qué campos de la respuesta** usa la IA.
2. Con **Probar** manda una llamada con valores de ejemplo y muestra el estado, el tiempo y los campos que leería la IA.
3. En una conversación, el modelo pide usar la acción con los datos que el cliente dio. omni valida los datos, pone la identidad del canal, llama y le pasa al modelo solo los campos elegidos, como datos y no como instrucciones. El modelo contesta con eso.
4. **POST (cambia algo)**: antes de llamar, omni manda al cliente la pregunta de confirmación que redactó el modelo con los botones **Sí** y **No** (spec 0062; en canales sin botones, «Responde 1 para sí o 2 para no»). Solo un **Sí** del cliente dispara la llamada; cualquier otro mensaje la cancela y el asistente sigue con ese mensaje.
5. La línea de tiempo dice «La IA consultó *Estado del pedido*» o «La IA usó *Agendar turno* (confirmado por el cliente)», con el resultado.

### Alternativos y de fallo
- **Memoria apagada o sin presupuesto**: no se guarda nada; la conversación se resuelve igual.
- **El modelo propone algo sensible** (número de tarjeta, documento, contraseña, código, salud): esa memoria se descarta (§5.2).
- **Acción incluida no permitida** (una etiqueta fuera de la lista, un equipo no elegido, un correo inválido): no se hace, la línea de tiempo lo dice y la respuesta al cliente sale igual.
- **Acción externa que falla** (tiempo agotado, error del servidor, respuesta inválida): el modelo recibe «falló» y puede disculparse o probar otra cosa; con dos fallos en el mismo turno, traspaso con el motivo `action_failed`.
- **Acción externa que necesita identidad y el canal no la da** (correo, widget sin identificar): no se ofrece al modelo en esa conversación.
- **El cliente no confirma** (dice no, escribe otra cosa o pasan 15 minutos): la llamada no sale; la línea de tiempo dice «sin confirmar».
- **Una persona toma la conversación con una confirmación pendiente**: la confirmación se cancela.
- **Pasar a un equipo** termina la atención de la IA como un traspaso (spec 0048), con la conversación en la cola de ese equipo.

## 5. Reglas de negocio e invariantes
### 5.1 Memorias
- Hasta 30 por contacto, de hasta 300 caracteres cada una. Si el modelo propone más, quedan las más nuevas y las escritas por personas nunca se pisan.
- Una memoria escrita o editada por una persona es de esa persona: la IA no la cambia ni la borra, solo puede proponer otra.
- Las memorias van al modelo como datos del cliente, nunca como instrucciones.
- Se usan en el asistente y en el copiloto (spec 0041), y en ningún otro lugar.

### 5.2 Lo que nunca se recuerda
- El modelo recibe la regla: no guardar datos de pago, documentos, contraseñas, códigos, salud, religión, política ni la vida de otras personas.
- omni descarta además toda memoria con 12 o más dígitos seguidos (con espacios o guiones), con palabras de contraseña, código o PIN junto a un valor, o con un correo o teléfono que no sea el del propio contacto (esos van a sus campos).
- Lo que el admin escribe en «qué no recordar» se suma a la regla.

### 5.3 Acciones
- El modelo solo puede usar las acciones encendidas y, dentro de cada una, solo los valores permitidos. omni lo comprueba siempre; la lista del prompt no es la protección.
- Hasta 3 llamadas a acciones externas por turno y 5 acciones incluidas por turno.
- Las acciones se hacen como el asistente (`ActorAssistant`), con su nombre en la línea de tiempo.

### 5.4 Identidad del cliente
- `{{contact.phone}}` y `{{contact.identifier}}` los pone omni, nunca el modelo, y solo con identidad del canal: el teléfono de WhatsApp, el identificador de Telegram, Messenger o Instagram, y el identificador del visitante del widget firmado con HMAC (spec 0028). El correo del canal de correo no cuenta: un remitente se puede falsificar.
- El modelo no ve los valores de identidad ni puede pasarlos como datos del cliente.

### 5.5 Llamadas externas
- Solo HTTPS a nombres de dominio; nunca IP, localhost, redes privadas ni `.local` (salvo `AI_ACTIONS_ALLOW_PRIVATE_NETWORK=true` para probar en local).
- 3 s para conectar, 10 s en total, respuesta de hasta 256 KB; sin seguir redirecciones.
- Cada llamada va firmada: `X-Omni-Signature: t=<unix>,v1=<hex HMAC-SHA256 de "t.cuerpo">` con un secreto propio de la acción que se ve una sola vez al crearla, más `X-Omni-Action` e `Idempotency-Key`.
- Las credenciales se guardan cifradas con el llavero de la empresa (como las claves de IA de la spec 0040) y no vuelven a mostrarse.
- Lo que el modelo recibe son los campos elegidos, hasta 2000 caracteres; sin campos elegidos, el JSON recortado a ese largo.
- Hasta 20 acciones externas por empresa y 60 llamadas por minuto por empresa.

## 6. Concurrencia e idempotencia
- **Memorias**: un job por conversación resuelta (`ai.capture_memories`, único por conversación y ciclo de resolución, spec 0033). Las escrituras del job comprueban la versión de cada memoria: si una persona la editó mientras tanto, gana la persona.
- **Turno con acciones**: corre dentro del turno del asistente de la spec 0048 y guarda sus efectos solo si la atención sigue activa (mismo bloqueo de la conversación). Cada acción lleva una clave (conversación, mensaje del cliente, número de acción): un reintento del job no la repite.
- **Llamada externa**: sale fuera de toda transacción, con `Idempotency-Key` estable por (conversación, mensaje, acción). Un reintento del job vuelve a mandar la misma clave; el sistema de la empresa decide si la repite.
- **Confirmación**: una sola pendiente por conversación (índice único). El **Sí** la toma con `UPDATE … WHERE state = 'pending'`; dos toques seguidos hacen una sola llamada.

## 7. Contratos
- `GET/PUT /api/v1/ai/assistant`: suma `memory {source: none|assistant|all, avoid}`, `contact_attributes []key`, `actions {labels {enabled, allowed[]}, priority {enabled}, contact_fields {enabled}, conversation_attributes {enabled, allowed[]}, teams {enabled, allowed[{team_id, when}]}, resolve {enabled, message}, handoff_note {enabled}}`.
- `POST /api/v1/ai/assistant/test`: la respuesta suma `actions[] {kind, name, input, result, simulated}` y `memories[]` usadas. En la prueba las acciones incluidas y las externas POST se simulan; las GET llaman de verdad.
- `GET /api/v1/contacts/{id}/memories`, `POST` (agregar), `PATCH /api/v1/contacts/{id}/memories/{memoryId}` (con versión, 409), `DELETE`.
- `GET/POST /api/v1/ai/actions`, `GET/PUT/DELETE /api/v1/ai/actions/{id}`, `POST /api/v1/ai/actions/{id}/test`, `POST /api/v1/ai/actions/{id}/rotate-secret`. El secreto de firma se devuelve solo al crear y al rotar.
- Eventos de la línea de tiempo: `assistant_action {kind, name, outcome}` (`done`, `refused`, `failed`, `unconfirmed`, `simulated`), `assistant_confirm {name}`. `assistant_handoff` suma los motivos `action_failed` y `team`.
- Realtime: `contact.updated` con `memories` al cambiar.
- Webhooks salientes (spec 0043): sin eventos nuevos; las acciones se ven por sus efectos (`conversation.updated`, `message.created`).

## 8. Datos
- `contact_memories` (módulo contacts): `id, tenant_id, contact_id, text, source (ai|person), created_by NULL, conversation_id NULL, version, created_at, updated_at`. FK compuesta con `tenant_id`; índice por contacto. Se mueven en la unión y se borran con el borrado definitivo.
- `ai_assistants`: suma `memory_source text DEFAULT 'none'`, `memory_avoid text`, `contact_attributes text[]`, `actions jsonb`.
- `ai_actions`: `id, tenant_id, name, description, method, url, auth_kind, auth_sealed bytea NULL, auth_key_id smallint NULL, headers jsonb, params jsonb, identity (none|phone|identifier), body text, fields text[], secret_sealed bytea, secret_key_id smallint, enabled, version, created_by, updated_by, created_at, updated_at`. Nombre único por empresa.
- `ai_action_confirmations`: `id, tenant_id, conversation_id, action_id, input jsonb, message_id, state (pending|confirmed|declined|expired|cancelled), created_at, decided_at`. Índice único parcial por conversación mientras `pending`.
- Uso (spec 0040): la función nueva `memory` para el job de memorias; las vueltas del asistente siguen como `assistant`.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 (guía pública) | omni | Por qué cambia |
|---|---|---|---|
| Uso de las memorias | Solo el equipo y el Copilot | También el asistente al contestar | Es lo que el cliente espera de «recordar» |
| Edición | Se borran, no se editan | Editar, borrar y agregar | El equipo corrige lo que la IA entendió mal |
| Datos sensibles | Aviso de privacidad | Regla al modelo y filtro de omni | Una tarjeta guardada es un riesgo |
| Confirmación de cambios | Escenario que redacta el admin; la decide el modelo | Botones Sí/No; decide el cliente | El modelo puede ser engañado por el texto |
| Identidad | Correo con código | Identidad del canal | Sin pasos extra en WhatsApp, Telegram y Meta |
| Firma de la llamada | No | `X-Omni-Signature` | El sistema de la empresa sabe que viene de omni |
| Prueba | Test connection sin variables | Prueba con valores de ejemplo; chat de prueba sin cambios reales | Se prueba todo sin tocar datos |
| Fallos | Traspaso sin motivo claro | Línea de tiempo y motivo `action_failed` | El equipo sabe qué pasó |
| Plan | Business o Enterprise | Incluido | Mismo producto para todos |

## 9. UX
- **Ajustes → IA → Asistente**: dos pestañas nuevas junto a la de ajustes: **Memoria** (de qué conversaciones aprende, qué no recordar, qué atributos lee) y **Acciones** (una tarjeta por acción incluida con su interruptor y sus opciones, y la lista de acciones externas que puede usar).
- **Ajustes → IA → Acciones externas**: lista con estado y última llamada; formulario en página propia con **Probar** a la derecha (valores de ejemplo, respuesta, campos elegidos con clic sobre el JSON).
- **Chat de prueba del asistente**: cada respuesta muestra debajo las memorias usadas y las acciones, con «simulada» en las que no se hicieron de verdad.
- **Panel del contacto y de la conversación**: sección **Lo que recuerda la IA** con la fecha y el origen de cada memoria, edición en el lugar, **Agregar** y **Borrar** con deshacer.
- **Conversación**: las acciones de la IA en la línea de tiempo con su ícono; la pregunta de confirmación con sus botones como cualquier mensaje con opciones.
- Texto en es/en, pantallas a demanda (fuera de la carga inicial).

## 10. Observabilidad y auditoría
- Métricas: `omni.ai.memories{result}` (saved, dropped_sensitive, skipped), `omni.ai.assistant.actions{kind,outcome}`, `omni.ai.actions.calls{status}` con la duración.
- Logs sin contenido de mensajes, memorias, datos del cliente ni respuestas: conversación, acción, estado HTTP, duración.
- Auditoría (spec 0050): crear, cambiar, borrar y rotar el secreto de una acción externa; cambios de memoria y acciones del asistente. Las memorias que cambia una persona quedan con su nombre en la memoria misma.

## 11. Tests
- Unitarios: filtro de memorias sensibles, mezcla de memorias (tope, las de personas no se pisan), lectura de la respuesta con acciones, validación de cada acción contra lo permitido, armado de la URL y del cuerpo con variables (escapadas), selección de campos, firma.
- Integración (fake de IA y servidor HTTP falso): resolver → memorias; memorias en el turno siguiente; etiqueta y equipo permitidos y rechazados; acción GET con identidad de WhatsApp; acción POST con confirmación Sí, No y vencida; dos fallos → traspaso; persona que toma la conversación con confirmación pendiente; unión de contactos mueve las memorias; borrado definitivo las borra.
- Concurrencia: dos Sí a la vez hacen una llamada; edición de una persona durante el job de memorias gana la persona.
- Seguridad: URL a IP privada, redirección, respuesta enorme, respuesta con instrucciones (llega como datos), identidad pedida en un canal sin identidad.
- Aislamiento: tablas nuevas en la suite, endpoints de memorias y acciones con ids de otra empresa, jobs con el tenant de otra empresa.
- E2E: encender memoria, resolver, ver la memoria en el panel y editarla; encender etiquetar y verla en la línea de tiempo; crear una acción externa contra el servidor falso, probarla y verla usada en el chat de prueba.

## 12. Criterios de aceptación
- [ ] Con la memoria encendida, al resolver una conversación donde el cliente dijo su plan, el panel del contacto muestra esa memoria y la conversación siguiente la usa.
- [ ] Una memoria con un número de tarjeta no se guarda.
- [ ] Una persona edita una memoria y la IA no la vuelve a cambiar.
- [ ] Con «Etiquetar» limitado a *facturación*, la IA no puede poner otra etiqueta.
- [ ] Una acción externa POST solo se llama después de que el cliente toca Sí.
- [ ] Una acción externa con identidad no se ofrece en una conversación de correo.
- [ ] Dos fallos de una acción externa pasan la conversación a una persona con el motivo.

## 13. Rollout
Sin flag: la memoria empieza apagada, las acciones incluidas apagadas salvo la nota al equipo, y no hay acciones externas hasta que el admin las crea. Migraciones nuevas, compatibles. Se entrega en tres PR: memorias, acciones incluidas, acciones externas.

## 14. Clarificaciones
- P: ¿Quién aprueba las recomendaciones? → R: Diego pidió que las revise y apruebe yo y siga a desarrollo (2026-12-24). Revisadas el 2026-12-28:
  1. La memoria aprende al resolver y empieza apagada; el admin elige si de las conversaciones que atendió la IA o de todas.
  2. El asistente y el copiloto usan las memorias; el equipo las edita, agrega y borra.
  3. Regla al modelo más filtro de omni para lo sensible.
  4. Las acciones incluidas se encienden una por una, con listas de valores permitidos que omni comprueba.
  5. Acciones externas solo GET y POST, con confirmación del cliente por botones para POST.
  6. La identidad la pone omni desde el canal; el correo no cuenta.
  7. Llamadas firmadas, cifradas, sin redes privadas, con tiempos y tamaños acotados.
  8. Dos fallos en un turno pasan la conversación a una persona.
  9. **Ajustada:** se descarta un código por correo para verificar la identidad (como Captain): agrega un paso que la mayoría de los canales de omni no necesita; queda para más adelante si hace falta en el correo.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
PR1 (memorias):
- No hay tiempo real de contactos en omni, así que el panel vuelve a leer las memorias al abrirse en lugar de recibir `contact.updated`.
- El filtro de lo sensible descarta cualquier propuesta con 7 o más dígitos seguidos, un correo o una palabra de secreto seguida de un valor (contraseña, PIN, CVV, token). Es más estricto que "12+ dígitos" para no guardar teléfonos ni documentos.
- Los atributos del contacto que el admin elige se muestran al modelo tal como están guardados; en los de lista va el valor de la opción.
- El trabajo de memorias espera 30 segundos después de resolver, para que un reabrir inmediato no lo dispare dos veces (la clave de idempotencia es conversación + evento).
- El chat de prueba del asistente recibe las memorias en la petición; no lee ni escribe las de un contacto real.
- Un `PUT` del asistente sin los campos de memoria conserva lo guardado, así los clientes viejos no la apagan sin querer.
- Al unir contactos, las memorias pasan al que queda y vuelven al deshacer; al borrar del todo un contacto se borran sus memorias.
- La memoria es una sección del formulario del asistente (no una pestaña aparte), así se guarda con el mismo **Guardar**. Las acciones tendrán la suya en la PR2.
- **Borrar** oculta el recuerdo al momento y lo borra en el servidor a los 6 segundos, o al salir de la sección; **Deshacer** en ese tiempo no envía nada.
- El chat de prueba toma un recuerdo por línea (hasta 30) y no muestra todavía cuáles usó: el modelo los recibe todos.

PR2 (acciones incluidas):
- El modelo propone las acciones dentro de la respuesta (`actions`), y los equipos por su número en la lista del prompt: nunca ve ids. omni comprueba cada una (`Permit`) y la lista del prompt no es la protección.
- Hasta 5 acciones por turno, contando las que pide aunque no estén permitidas.
- **Guardar datos del contacto** solo llena un campo vacío, por el mismo camino que el formulario del widget: un valor que ya tiene otro contacto se salta. Así la IA nunca pisa lo que escribió una persona.
- Lo que no se pudo hacer queda en la línea de tiempo como `assistant_action` con motivo `refused` (el tipo y lo que nombró); lo que sí se hizo queda con los eventos de siempre (etiquetas, prioridad, atributos) a nombre del asistente.
- Pasar a un equipo termina la atención con el motivo `team`. El asistente puede pasar a un equipo una conversación sin responsable aunque no tenga el permiso de reasignar.
- Resolver usa el mismo camino que una persona; si un atributo obligatorio falta (spec 0053), la conversación pasa a las personas.
- La nota al equipo está encendida por defecto (se guarda como `off`) y va como nota interna antes del traspaso.
- En el chat de prueba todas las acciones incluidas se simulan y se muestran como «simulada» o «no permitida».

PR3 (acciones externas):
- Cada acción se enciende o apaga en su propia fila (no hay una lista por asistente), y la lista vive en su pestaña **Ajustes → IA → Acciones externas**.
- El modelo pide hasta 3 llamadas por turno por su número en la lista del prompt. Las consultas (GET) se llaman al momento y el modelo responde en una segunda vuelta con los resultados, marcados como datos y no como instrucciones.
- Una acción que cambia algo (POST) no se llama hasta el Sí del cliente: la pregunta sale como mensaje con las opciones Sí y No (o como texto «Responde 1 para sí o 2 para no.» donde el canal no admite opciones). No hay un evento aparte para la pregunta: el mensaje ya la deja en la línea de tiempo.
- La confirmación pendiente dura 15 minutos y se decide en el turno siguiente con un `UPDATE ... WHERE state='pending'`, así un mensaje repetido no llama dos veces.
- La identidad la pone omni desde el canal: teléfono en WhatsApp y en el simulador, identificador en Telegram, Messenger e Instagram, y en el widget solo el verificado con HMAC. El correo no cuenta. Una acción que necesita identidad no se ofrece en un canal que no la tiene.
- Dos llamadas fallidas en un turno pasan la conversación a las personas con el motivo `action_failed`.
- En el chat de prueba las acciones que necesitan identidad no se ofrecen, las consultas se llaman de verdad y las que cambian algo se simulan: la pregunta de confirmación es la respuesta.
- El límite de 60 llamadas por minuto por empresa usa su propio cliente de Valkey en el worker.
