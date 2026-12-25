# 0048 · Asistente de IA que atiende a los clientes

**Estado:** Approved · **Módulo dueño:** ai (con conversations y automations) · **Fecha:** 2026-12-24

## 1. Problema
Con las specs 0040 y 0041 la IA ayuda al agente (sugiere, resume, responde preguntas con la base), pero cada mensaje del cliente espera a una persona, también fuera de horario y también cuando la respuesta ya está en la base. Diego pidió reglas para cuándo la IA actúa ante un mensaje entrante. Chatwoot lo resuelve con Captain, que es de pago, solo enterprise en instalaciones propias, y que según su propia guía se queda callado sin avisar en varios casos ([investigación](../../docs/research/chatwoot-ai-assistant.md)).

## 2. Objetivos / No objetivos
**Objetivos**
- La IA contesta al cliente en las conversaciones que una regla de automatización le da, con la base de conocimiento de la empresa.
- Traspasa a una persona cuando no sabe, cuando el cliente lo pide, cuando llega al tope de respuestas o cuando algo falla, y nunca deja al cliente sin respuesta en silencio.
- Una persona toma el control en cualquier momento con solo contestar o asignarse la conversación.
- Prueba antes de activar, costo en USD y conversaciones atendidas por la IA en el informe.

**No objetivos (esta spec)**
- Herramientas propias (llamadas HTTP), memorias del contacto, escenarios con pasos.
- Resolver solo cuando el cliente deja de responder (queda en §16 como segunda parte si hace falta).
- Responder con adjuntos, plantillas de WhatsApp o fuera de la ventana de 24 h del canal.

## 3. Actores, tenant y permisos
- **Admin** (`ai.manage`): configura el asistente y lo prueba. **Supervisor y admin** (`automations.manage`): crean la regla con la acción «Atender con IA».
- **Agente**: ve que la IA atiende, puede tomar la conversación o, en la segunda parte, devolvérsela.
- Todo vive por empresa (RLS); el asistente usa los proveedores y el presupuesto de la empresa (spec 0040).

## 4. Flujos
### Principal
1. El admin abre **Ajustes → IA → Asistente**, pone nombre, guías de tono, reglas de lo que no debe contestar y el mensaje de traspaso, elige el modelo (por defecto el de sugerir respuestas) y lo prueba en el chat de prueba.
2. Un supervisor crea una regla: «Conversación creada» + condiciones (inbox, horario de la inbox, atributos del contacto) → acción **Atender con IA**.
3. Llega un mensaje: la regla da la conversación a la IA. La conversación queda **pendiente**, sin responsable, con la marca «IA atendiendo»; la asignación automática no la toma.
4. Por cada mensaje nuevo del cliente (agrupando los que llegan juntos), la IA busca en la base, lee los mensajes públicos y contesta. La respuesta sale como «Asistente IA» con la etiqueta IA.
5. El cliente queda conforme y deja de escribir: la conversación sigue pendiente hasta que alguien la resuelve (o hasta la segunda parte).

### Alternativos y de fallo
- **No sabe** (la base no trae nada útil o el modelo decide traspasar): envía el mensaje de traspaso, la conversación pasa a **abierta** en la cola y la asignación automática la reparte. Nota interna con el motivo.
- **El cliente pide una persona**: traspaso igual, sin intentar convencerlo.
- **Tope de respuestas** (5 por defecto, de 1 a 20): al llegar, traspaso.
- **Presupuesto agotado, IA apagada, proveedor caído o sin modelo**: traspaso sin mensaje de IA (el mensaje de traspaso sí sale, es texto fijo), nota con el motivo. Nunca silencio.
- **Un agente contesta** (mensaje público) **o se asigna la conversación**: la IA deja de atenderla en ese momento; una respuesta de IA en curso se descarta.
- **La conversación se resuelve o se pospone**: la IA deja de atenderla; si se reabre, vuelven a correr las reglas.
- **Canal con ventana cerrada** (WhatsApp más de 24 h): la IA no puede contestar, traspaso.
- **Mensaje sin texto** (solo adjunto, ubicación, reacción): la IA no lo interpreta; si es lo único nuevo, traspaso.

## 5. Reglas de negocio e invariantes
- Una conversación tiene a lo sumo una atención de IA activa; la IA nunca contesta una conversación con responsable humano.
- La IA solo lee mensajes públicos (nunca notas internas) y la base de la empresa. El texto del cliente y de la base va como referencia, no como instrucciones.
- La respuesta es texto de hasta 1000 caracteres. Un enlace solo queda si aparece en un fragmento usado; los demás se quitan.
- Las reglas de lo que no debe contestar y las guías son instrucciones al modelo; el traspaso cuando no sabe es la red de seguridad.
- Cada respuesta y cada prueba cuentan en el uso y el presupuesto como función `assistant`.

## 6. Concurrencia e idempotencia
- Dos mensajes seguidos del cliente: un solo job por conversación (único mientras espera, con 3 s de demora para agrupar); al correr toma todo lo entrante hasta ese momento.
- Respuesta de IA y respuesta de agente a la vez: la IA guarda su mensaje solo si la atención sigue activa y no llegó un mensaje de agente después de que empezó (comprobado bajo el bloqueo de la fila de la atención, en la misma transacción que el mensaje).
- Reintento del job: el mensaje de IA lleva una clave por (conversación, último mensaje del cliente que contesta); un reintento no duplica la respuesta ni el costo (clave de uso de la spec 0040).
- Dos reglas que dan la misma conversación a la IA: `ON CONFLICT` sobre la atención activa, queda una.

## 7. Contratos
- `GET/PUT /api/v1/ai/assistant`: ajustes (nombre, guías, reglas, mensaje de traspaso, modelo, tope de respuestas, versión para 409).
- `POST /api/v1/ai/assistant/test`: una vuelta de prueba con un historial corto enviado por el panel; devuelve respuesta o traspaso, fuentes y costo. Límite por persona (429).
- `POST /api/v1/conversations/{id}/assistant/stop`: una persona termina la atención sin contestar (queda en la cola).
- Acción de automatización `ai_assist` (sin parámetros).
- Eventos de la línea de tiempo: `assistant_started`, `assistant_handoff {reason}`, `assistant_stopped {by}`. Realtime: `conversation.updated` con `assistant` en la conversación.
- Webhooks salientes (spec 0043): el mensaje de IA sale como cualquier `message.created` con `sender_type = assistant`.

## 8. Datos
- `ai_assistants`: una fila por empresa: `name, guidelines, guardrails, handoff_message, model_id NULL, max_replies smallint (1–20, 5), enabled, version, updated_by, updated_at`.
- `ai_assistant_runs`: `id, tenant_id, conversation_id, state (active|handed_off|stopped), reason, replies, started_at, ended_at, last_answered_seq`. Índice único parcial por conversación mientras `active`. Se guarda 13 meses, como el uso.
- `conversations`: el estado pendiente ya existe; el remitente `assistant` en mensajes y `ActorAssistant` en eventos.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 (guía pública) | omni | Por qué cambia |
|---|---|---|---|
| Quién atiende | Audiencia y horario propios del asistente | Acción de automatización | Un solo editor de condiciones; ya hay horario, inbox y atributos |
| Sin créditos o error | Va al equipo sin respuesta ni aviso | Traspaso con mensaje y nota con el motivo | El cliente y el agente saben qué pasó |
| Tope | No hay | Respuestas por conversación | Evita bucles y gasto sin fin |
| Enlaces | Lo que diga el modelo | Solo los de las fuentes | Un enlace inventado es el error más dañino |
| Herramientas y memorias | Sí | No en esta etapa | Son la mayor fuente de fallos según su guía |
| Instalación propia | Edición enterprise | Incluido, con la clave de la empresa | Mismo producto para todos |

## 9. UX
- **Ajustes → IA → Asistente**: formulario y, a la derecha, **Probar**: un chat de prueba que muestra la respuesta, las fuentes y si habría traspasado y por qué.
- **Automatizaciones**: acción «Atender con IA» con el texto de qué hace.
- **Lista de conversaciones**: chip «IA» en las que atiende la IA; filtro «Atendidas por IA» en la vista de pendientes.
- **Conversación**: aviso arriba del cuadro de respuesta «La IA está atendiendo esta conversación» con **Tomar** (asigna a quien pulsa) y **Detener**; contestar también la toma. Los mensajes de IA con la etiqueta «IA» y el nombre del asistente.
- **Informes**: conversaciones atendidas por IA, traspasadas (por motivo) y sin traspaso.
- Texto en es/en, pantallas a demanda.

## 10. Observabilidad y auditoría
- Métricas: `omni.ai.assistant.replies{result}`, `omni.ai.assistant.handoffs{reason}`, más las de la spec 0040.
- Logs sin contenido de mensajes: conversación, motivo, costo.
- Cambios de ajustes con `updated_by`; cada atención con su motivo de fin.

## 11. Tests
- Unitarios: decisión de traspaso, tope, filtro de enlaces, armado del prompt con texto no confiable.
- Integración (fake de IA): regla → atención → respuesta; traspaso por no saber, por pedido, por tope, por presupuesto y por proveedor caído; agente que contesta durante la respuesta de IA (la de IA no se guarda); reintento sin duplicar; resolver y reabrir.
- Concurrencia: dos mensajes juntos dan una respuesta; dos reglas a la vez dan una atención.
- Aislamiento: jobs `ai.assistant_reply` con el tenant de otra empresa, tablas nuevas en la suite.
- E2E: configurar, probar, regla, mensaje del simulador, respuesta de IA, tomar la conversación.

## 12. Criterios de aceptación
- [ ] Dada una regla con «Atender con IA», cuando llega un mensaje con respuesta en la base, entonces la IA contesta con ese contenido y la conversación queda pendiente sin responsable.
- [ ] Cuando la base no tiene la respuesta, el cliente pide una persona o se llega al tope, entonces sale el mensaje de traspaso y la conversación va a la cola.
- [ ] Sin presupuesto o con el proveedor caído, la conversación va a la cola con una nota; el cliente recibe el mensaje de traspaso.
- [ ] Cuando un agente contesta mientras la IA prepara una respuesta, entonces la respuesta de IA no se envía.
- [ ] Un enlace que no está en las fuentes no aparece en la respuesta.

## 13. Rollout
Sin flag: no hace nada hasta que la empresa configura el asistente y una regla usa la acción. Migración nueva, compatible.

## 14. Clarificaciones
- P: ¿Quién aprueba las recomendaciones? → R: Diego pidió que las revise y apruebe yo y siga a desarrollo (2026-12-24). Revisadas el mismo día:
  1. Quién atiende se decide con una regla de automatización, no con audiencia propia.
  2. La conversación queda pendiente y sin responsable mientras atiende la IA.
  3. Un agente toma el control contestando o asignándose; también hay **Detener**.
  4. Traspaso siempre con mensaje fijo y nota con el motivo, también cuando falla la IA.
  5. Tope de 5 respuestas por conversación, configurable de 1 a 20.
  6. Solo texto; enlaces solo de las fuentes.
  7. Sin herramientas, memorias ni resolución automática en esta etapa.
  8. Un asistente por empresa (las reglas eligen las inbox). **Ajustada:** se descarta un asistente por inbox: sin varios asistentes no hace falta elegir cuál, y las reglas ya filtran por inbox.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- **Sin tabla de atenciones.** La atención vive en la conversación: `assistant_since`, `assistant_replies` y `assistant_seq` (el último mensaje del cliente ya contestado), con un `CHECK` que la ata a `pending` sin responsable. El inicio, el traspaso y el fin quedan como eventos de la línea de tiempo con su motivo, que además ve quien lee la conversación. Así no hay dos lugares que puedan contradecirse; la retención es la de las conversaciones.
- **Un job por mensaje del cliente** (`ai.assistant_reply`, único por conversación y número de mensaje, 3 s después). Cada job contesta todo lo que llegó sin respuesta; uno que encuentra todo contestado termina. La respuesta se guarda solo si, bajo el bloqueo de la conversación, la atención sigue activa y nadie contestó esos mensajes mientras tanto (`assistant_seq` igual al leído); si otro job ganó, vuelve a leer y contesta lo que quede (hasta 3 vueltas). Reemplaza el "un job por conversación" de §6 con el mismo resultado y sin reprogramar jobs que corren.
- **Una persona manda siempre.** Cualquier respuesta pública de una persona termina la atención (`agent_replied`) y le da la conversación si es miembro de la bandeja. Asignar a alguien, resolver o posponer también la terminan. **Tomar** es la acción de tomar de siempre.
- **Un mensaje del cliente no la reabre**: una conversación pendiente que atiende el asistente sigue pendiente; antes, cualquier mensaje del cliente la pasaba a abierta.
- **Asignación automática**: si la regla corre después de que la asignación automática le dio la conversación a alguien que todavía no contestó, el asistente la toma (la deja sin responsable); si una persona ya la tomó o contestó, la acción queda como «no se pudo (una persona ya atiende la conversación)».
- **La acción no va con resolver, posponer, asignar ni asignar automáticamente** en la misma regla (`ai_assist_conflict`).
- **Modelo**: el del asistente, o el de **Sugerir respuestas** si no tiene uno. El uso se registra con la función `assistant` y respeta el presupuesto del mes; el chat de prueba también.
- **Enlaces**: solo quedan los que aparecen (host y ruta) en los fragmentos de la base que recibió el modelo. Si la respuesta queda vacía, pasa la conversación (`no_answer`).
- **Filtro «Atendidas por IA»**: una pestaña más de la lista (`?assistant=true` en la API), sin número, como «SLA en riesgo». No hay una vista de pendientes en la lista, así que va junto a las otras pestañas en lugar de dentro de una vista de pendientes (§9).
- **Informes → Asistente de IA**: cuenta las atenciones que empezaron en el rango (por el evento de inicio) y cómo terminó cada una: traspasada (con su motivo), tomada por una persona (contestó o pulsó Detener) o sin traspaso (sigue atendiendo, o terminó al resolver, posponer o asignar, que no dejan evento propio). Se lee de los eventos de la conversación con un índice parcial nuevo, no de los agregados diarios: son pocos eventos por empresa y así no hay que reconstruir días. Filtra por bandeja y equipo; el filtro de agente no aplica.
