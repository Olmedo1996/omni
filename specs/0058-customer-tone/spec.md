# 0058 · Tono del cliente y prioridad automática

**Estado:** Approved · **Módulo dueño:** ai (la lectura del tono); conversations (el tono y la prioridad) · **Depende de:** 0018, 0040, 0054 · **Fecha:** 2026-12-27

> Referencias: [investigación](../../docs/research/customer-tone-chatwoot-libredesk.md), [ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md) (punto 6 del orden). Ni Chatwoot comunitario ni libredesk lo tienen: es una mejora propia.

## 1. Problema
En una bandeja con muchas conversaciones, el cliente molesto o con un apuro real espera lo mismo que el que pregunta un horario. El agente lo descubre recién al abrir la conversación, y la prioridad solo cambia si alguien la toca.

## 2. Objetivos / No objetivos
**Objetivos**
1. Leer con IA el tono de lo que escribe el cliente: positivo, neutral o negativo, y si hay urgencia.
2. Mostrarlo donde se decide qué atender: una marca en la fila de la lista (solo negativo o urgente) y en la cabecera de la conversación, con el motivo en una línea.
3. Subir sola la prioridad cuando el cliente está molesto (a Alta) o con urgencia (a Urgente), si la empresa lo enciende.
4. Filtrar la lista por tono.
5. Costo visible y dentro del presupuesto de la 0040.

**No objetivos**
- Intención o tema (ya está «Clasificar con IA» en las reglas, 0040).
- Bajar la prioridad sola.
- Condición de tono en las reglas y números de tono en Informes (segunda parte).
- Leer el tono de lo que escriben los agentes.

## 3. Actores, tenant y permisos
- **Administrador** (`ai.manage`): elige el modelo de «Tono del cliente» y enciende las dos casillas.
- **Quien ve la conversación**: ve el tono y filtra por él.
- El tenant sale de los metadatos del job.

## 4. Flujos
1. Ajustes → IA → Funciones y límites: «Leer el tono del cliente» con un modelo de chat (sin modelo propio usa el de clasificar y luego el de respuestas). Casillas: «Leer solo el tono de los clientes» y «Subir la prioridad si el cliente está molesto o tiene urgencia».
2. El cliente escribe tres mensajes seguidos y enojados. 20 segundos después del primero se lee el tono una vez con los últimos mensajes del cliente.
3. La fila muestra «Molesto» (o «Urgente») y la conversación sube a Alta (o Urgente). El historial dice «La IA subió la prioridad de Sin prioridad a Alta por el tono del cliente».
4. Un agente baja la prioridad a Media: queda así. Solo vuelve a subir si el tono empeora (de molesto a urgente).
5. El cliente agradece: el tono pasa a positivo y la marca desaparece; la prioridad no baja.

## 5. Reglas de negocio e invariantes
1. Solo corre con la IA encendida, la casilla marcada y un modelo para la función.
2. Solo mensajes del cliente con texto, o con transcripción o lectura de imagen ya hecha (0054). Una nota, un mensaje del agente o del asistente no cuentan.
3. Se lee con hasta los últimos 10 mensajes del cliente y 4000 caracteres, como datos citados, nunca como instrucción.
4. Una lectura por conversación cada vez: varios mensajes seguidos dan un solo llamado (espera de 20 s). Un mensaje ya leído no se vuelve a leer.
5. Respuesta del modelo en JSON: `tone` (`positive`, `neutral`, `negative`), `urgent` (bool) y `reason` (hasta 140 caracteres, en el idioma en que escribe el cliente). Una respuesta que no se entiende no cambia nada.
6. Prioridad: negativo pide al menos Alta, urgente pide Urgente. Solo sube si la actual es menor y si lo pedido es mayor que lo último que pidió la IA en esa conversación; nunca baja.
7. Cuenta para el presupuesto del mes; no gasta el tope diario de ninguna persona. Pasado el presupuesto no se lee y no se reintenta.
8. El motivo es texto sobre el cliente: nunca va a los logs.
9. Una conversación resuelta no se lee; al reabrirse vuelve a leerse con el siguiente mensaje.

## 6. Concurrencia e idempotencia
- Cada mensaje del cliente encola su lectura 20 s después, con clave única por mensaje. Al correr, la de un mensaje que ya no es el más nuevo termina sin llamar: la del más nuevo lee también los anteriores. Así varios mensajes seguidos dan una llamada y uno que llega mientras otra lectura corre tiene la suya (ver §15).
- Se guarda `tone_seq`, el último mensaje leído; el resultado se guarda solo si es más nuevo que el guardado, así dos lecturas que se cruzan no retroceden.
- La subida de prioridad es un `UPDATE … WHERE` con la prioridad y la versión leídas: si alguien la cambió en el medio, gana la persona.
- Hasta 3 intentos con espera creciente si falla el proveedor.

## 7. Contratos
### API
- `Conversation` suma `tone`: `null` o `{value: positive|neutral|negative, urgent: bool, reason: string, at: date-time}`.
- `GET /conversations` acepta `tone=upset`: negativo o urgente.
- `AISettings.models` suma la función `tone`; `AISettings` suma `auto_tone` y `tone_raises_priority`.
- Evento de conversación `tone_priority_raised` con `{from, to}`.

### Realtime
- `conversation.updated` cuando cambia el tono o la prioridad.

## 8. Datos
- `conversations`: `tone` (`none|positive|neutral|negative`, default `none`), `tone_urgent` bool, `tone_reason` text, `tone_seq` bigint, `tone_at` timestamptz, `tone_raised_to` (prioridad o null).
- `ai_settings`: `auto_tone`, `tone_raises_priority` (bool, default false).
- Índice parcial para el filtro: `(tenant_id, last_activity_at)` donde `tone = 'negative' OR tone_urgent`.

## 9. UX
- Fila: una etiqueta chica roja «Molesto» o «Urgente», junto a la prioridad. Nada para positivo o neutral.
- Cabecera de la conversación: «Tono: Molesto · el cliente dice que nadie le responde hace dos días», con la hora.
- Filtro de la lista: «Molestos o urgentes».
- Ajustes → IA: la función y las dos casillas, con el costo estimado por mensaje.

## 10. Observabilidad y auditoría
- Métrica `omni.ai_tone` por resultado (`read`, `skipped`, `failed`). El uso queda en Uso de IA como «Tono del cliente».
- Cambiar las casillas queda en la auditoría como cualquier ajuste de IA.

## 11. Tests
- Dominio: lectura del JSON, cuándo sube la prioridad y cuándo no.
- Integración: mensajes seguidos dan un llamado, tono guardado, prioridad sube una vez, la persona gana, presupuesto, aislamiento entre empresas.
- Web: marca en la fila, cabecera, filtro, ajustes.
- E2E con el proveedor falso.

## 12. Criterios de aceptación
1. Un cliente molesto aparece como «Molesto» en la lista sin abrir la conversación.
2. Con la casilla encendida, sube a Alta una sola vez, y no vuelve a subir si un agente la baja, salvo que empeore.
3. Tres mensajes seguidos cuestan un solo llamado.

## 13. Rollout
Un PR (backend, panel, guía). Apagado de entrada. Segunda parte: condición en reglas e Informes.

## 14. Clarificaciones
Recomendaciones aprobadas por la propia sesión bajo la regla de Diego del 2026-12-24 («Continúa automáticamente»):
1. Tres valores y una marca de urgencia, no una escala de 1 a 5: más fácil de leer y de usar en filtros.
2. Solo se marca lo negativo o urgente en la fila (lista sobria, 0057).
3. La prioridad nunca baja sola.
4. Espera de 20 s para juntar mensajes seguidos.
5. El modelo cae al de clasificar y luego al de respuestas si la función no tiene uno.

## 15. Notas de implementación
- La primera idea era un solo job por conversación mientras espera. River exige que la clave única cubra también los jobs en curso, y un mensaje que llegaba justo al terminar una lectura quedaba sin leer (lo encontró la prueba de integración). Por eso cada mensaje tiene su job y el de un mensaje viejo termina solo.
- El motivo sale en el idioma del cliente, no en el de la empresa: el modelo lo escribe a partir de sus mensajes y así no inventa una traducción.
- El filtro de la lista es `tone=upset` (negativo o urgente) y muestra solo abiertas, como la marca de la fila.
- La lista no cuenta los molestos en la pestaña, como «SLA en riesgo» y «Atendidas por IA».
- Segunda parte, más adelante: condición «tono del cliente» en las reglas e informe de tono.
