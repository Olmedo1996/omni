# 0063 · Constructor visual de flujos

**Estado:** Approved · **Módulo dueño:** `flows` (nuevo), con `conversations` y `automations` · **Fecha:** 2026-12-27

## 1. Problema
Para atender solo lo repetido («¿Ventas, soporte o pagos?», pedir el email, avisar el horario y pasar a una persona) hoy hay que encadenar reglas o usar la IA. Chatwoot pide programar un bot externo (ver `docs/research/chatwoot-flow-builder.md`). Es la segunda mitad del punto 10 del plan 07, sobre los mensajes con opciones (0062).

## 2. Objetivos / No objetivos
Objetivos:
- Un lienzo donde se arrastran bloques desde una paleta, se conectan con flechas y, al tocar un bloque o una flecha, sus ajustes se abren en un panel a la derecha.
- Bloques: Inicio, Mensaje, Pregunta con opciones, Pregunta abierta, Condición, Acción, Esperar, Pasar a una persona, Atender con IA y Fin.
- Validar en el lienzo antes de publicar; borrador que se guarda solo y versiones publicadas.
- Ejecutar el flujo por conversación: avanza con cada respuesta del cliente, espera con tiempo límite y nunca deja al cliente sin salida.
- Empezar un flujo desde una regla (acción «Iniciar flujo») y detenerlo desde la conversación.
- **Probar** el flujo en el constructor, sin canal.

No objetivos (por ahora):
- Llamadas a APIs externas desde un bloque y un bloque de IA que solo clasifica (segunda parte, §16 si hace falta).
- Plantillas de WhatsApp dentro del flujo y mensajes fuera de la ventana de 24 h.
- Adjuntos y carruseles en los bloques.
- Estadísticas por bloque (cuántos llegaron a cada uno).
- Flujos que empiezan solos sin regla.

## 3. Actores, tenant y permisos
- **Supervisor y admin** (`automations.manage`): crean, editan, prueban, publican, archivan flujos y los usan en reglas.
- **Agente**: ve que un flujo atiende la conversación y puede **Detener** o **Tomar** (como con la IA).
- Todo por empresa (RLS). El flujo escribe como remitente `flow` con el nombre del flujo.

## 4. Flujos
### Principal
1. En **Automatizaciones → Flujos → Nuevo flujo**, el lienzo empieza con el bloque Inicio. Se arrastran bloques desde la paleta, se conectan y se configuran en el panel derecho.
2. El borrador se guarda solo. **Publicar** valida y crea la versión 1.
3. Una regla con «Iniciar flujo» (por ejemplo, conversación nueva en la bandeja de WhatsApp, fuera de horario) lo empieza en esa conversación, que queda **pendiente** sin responsable.
4. El flujo manda sus mensajes; en una pregunta espera la respuesta del cliente y sigue por la salida de la opción elegida (tocada o escrita, spec 0062).
5. Termina en **Pasar a una persona** (la conversación pasa a abierta en la cola, con una nota del recorrido), **Atender con IA** (la toma el asistente, spec 0048) o **Fin** (queda como estaba, o resuelta si el bloque lo dice).

### Alternativos y de fallo
- **El cliente escribe otra cosa** en una pregunta con opciones: sale por «Otra respuesta» si está conectada; si no, repite la pregunta una vez y luego pasa a una persona.
- **Respuesta inválida** en una pregunta abierta (email o teléfono que no valida): repite con el aviso del bloque hasta 2 veces y luego sale por «Sin respuesta válida» o pasa a una persona.
- **El cliente no responde** dentro del tiempo del bloque (por defecto 24 h): sale por «Sin respuesta» si está conectada; si no, termina sin mensaje y la conversación queda como estaba.
- **Una persona contesta** (mensaje público) **o se asigna**: el flujo se detiene en ese momento.
- **La conversación se resuelve o se pospone**: el flujo se detiene.
- **Ventana de WhatsApp cerrada** o canal que rechaza el envío: pasa a una persona con la nota del motivo.
- **Bucle sin espera** (más de 50 bloques seguidos sin esperar al cliente): pasa a una persona, motivo `loop`.
- **El flujo se archiva o se publica otra versión**: las conversaciones en curso terminan con la versión con la que empezaron.
- **Atender con IA** sin asistente listo: pasa a una persona (mismo motivo que la spec 0048).
- **Ya hay una atención automática** (otro flujo o la IA): «Iniciar flujo» no hace nada y la regla lo anota en su historial.

## 5. Reglas de negocio e invariantes
- Un flujo tiene un solo bloque Inicio y a lo sumo 100 bloques y 200 flechas. Cada salida va a un solo bloque; a un bloque pueden llegar varias.
- Para publicar: cada salida obligatoria conectada (la de un Mensaje, cada opción de una Pregunta, la de una Acción, Esperar y Condición sí/no); «Otra respuesta», «Sin respuesta» y «Sin respuesta válida» son opcionales. Los bloques a los que no se llega son un aviso, no un error. Los ciclos se permiten (menú que vuelve).
- Mensaje y pregunta: texto de 1 a 1024 caracteres con las variables de respuestas guardadas (spec 0024); opciones con los límites de la 0062.
- Pregunta abierta guarda en nombre, email o teléfono del contacto, o en un atributo de contacto o conversación (spec 0038), validado por su tipo.
- Condición usa los campos de las reglas que no dependen del mensaje (horario, canal, bandeja, etiquetas, prioridad, atributos, datos del contacto), más «respuesta guardada en este flujo».
- Acción usa las acciones de las reglas que no mandan mensajes: etiquetas, prioridad, equipo, asignar, atributo.
- Una conversación tiene a lo sumo una atención automática activa: un flujo o el asistente de IA.
- La versión publicada es inmutable; una corrida queda atada a su versión.
- El flujo nunca contesta una conversación con responsable humano.

## 6. Concurrencia e idempotencia
- Un solo job de avance por conversación (único mientras espera); toma bajo bloqueo la fila de la corrida.
- Cada mensaje del flujo lleva `client_message_id` derivado de (corrida, bloque, paso): un reintento no lo duplica.
- Respuesta del cliente y vencimiento del tiempo a la vez: gana el que toma primero el bloqueo; el otro ve que la corrida ya avanzó y no hace nada.
- Agente que contesta mientras el flujo envía: el flujo guarda su mensaje solo si la corrida sigue activa y no llegó un mensaje de agente después (como la IA, spec 0048).
- Edición del borrador con `version` (409 si cambió); dos publicaciones a la vez: una sola gana el número.

## 7. Contratos
- `GET/POST /api/v1/flows`, `GET/PATCH/DELETE /api/v1/flows/{id}` (borrador con `version` para 409; borrar solo si nunca corrió, si no archivar).
- `POST /api/v1/flows/{id}/publish` → versión nueva o 422 con los problemas por bloque (`node_id`, `code`).
- `POST /api/v1/flows/{id}/archive` y `/restore`.
- `POST /api/v1/flows/{id}/test`: paso de prueba sin canal (grafo del borrador, estado y entrada del cliente) → mensajes que saldrían y estado nuevo.
- `POST /api/v1/conversations/{id}/flow/stop`.
- Reglas: acción `start_flow` con `flow_id`. Conversación: `flow: {run_id, flow_id, name, node_id, since}` o nulo.
- Eventos de la línea de tiempo: `flow_started`, `flow_ended {reason}` (`completed`, `handoff`, `assistant`, `stopped`, `no_answer`, `failed`, `loop`). Realtime `conversation.updated`.

## 8. Datos
- `flows`: `id, tenant_id, name, description, draft jsonb, version int, published_version_id NULL, archived_at NULL, created_by, created_at, updated_at`.
- `flow_versions`: `id, tenant_id, flow_id, number, graph jsonb, published_by, published_at` (sin UPDATE).
- `flow_runs`: `id, tenant_id, flow_id, version_id, conversation_id, state (active|completed|handed_off|stopped|failed), node_id, retries smallint, wait_until NULL, answers jsonb, reason NULL, started_at, ended_at NULL`. Índice único parcial por conversación mientras `active`. Se guardan 13 meses.
- El grafo: `{nodes: [{id, type, position: {x, y}, data}], edges: [{id, source, source_handle, target}]}`, el mismo formato que dibuja el lienzo.
- FK compuestas con tenant, RLS y semilla de aislamiento para las tres tablas.

### Referencia Chatwoot y mejoras
Ver `docs/research/chatwoot-flow-builder.md`: Chatwoot no tiene constructor; omni toma el estado pendiente y el traspaso, y suma lienzo, versiones, prueba y detención al contestar.

## 9. UX
- **Automatizaciones** con pestañas **Reglas** y **Flujos**. La lista de flujos muestra nombre, estado (Borrador, Publicado v3, Archivado), conversaciones en curso y fecha.
- **Constructor** a todo el ancho, con React Flow (ADR nuevo, carga solo en esta página):
  - Arriba: nombre editable, estado, «Guardado», **Probar**, **Publicar**.
  - Izquierda: paleta de bloques que se arrastran al lienzo (o se agregan con clic).
  - Centro: lienzo con zoom, encuadre, minimapa, cuadrícula, deshacer y rehacer, borrar con Supr, mover con flechas. Cada bloque muestra su resumen y sus salidas con nombre («Ventas», «Otra respuesta», «Sí», «No»).
  - Derecha: al tocar un bloque o una flecha, un panel lateral con sus ajustes (como libredesk); con nada elegido, los ajustes del flujo.
  - Problemas marcados en rojo en el bloque y en una lista que lleva a cada uno.
  - **Probar**: un chat a la derecha que corre el borrador paso a paso, con el bloque actual resaltado.
- **Regla**: acción «Iniciar flujo» con selector de flujos publicados. El bloque Inicio enlaza a «Crear la regla que lo inicia».
- **Conversación**: aviso arriba del editor «El flujo «Bienvenida» atiende esta conversación» con **Tomar** y **Detener**, chip «Flujo» en la lista, mensajes con el nombre del flujo y una nota del recorrido al traspasar.
- Textos en es y en; es de referencia.

## 10. Observabilidad y auditoría
- Métricas `omni.flows.runs` por resultado y `omni.flows.steps` por tipo de bloque. Logs sin textos del cliente.
- Auditoría (spec 0050): crear, publicar, archivar y borrar flujos.

## 11. Tests
- Unitarios: validación del grafo (inicio único, salidas, límites, ciclos), cada bloque, coincidencia de opciones, validación de email y teléfono, guardia de bucle.
- Integración: corrida completa con Telegram falso (menú, pregunta abierta, condición de horario, traspaso), tiempo vencido, agente que contesta a mitad, reintento sin duplicar, IA sin asistente.
- Concurrencia: respuesta y vencimiento a la vez; dos reglas que inician el flujo a la vez.
- Aislamiento: las tres tablas nuevas.
- Web: validación y conversión del grafo, panel derecho, prueba.
- E2E: armar un flujo de dos opciones, publicarlo, iniciarlo con una regla desde el widget y elegir.

## 12. Criterios de aceptación
- [ ] Dado un flujo publicado con «Ventas / Soporte», cuando una regla lo inicia, el cliente recibe la pregunta y su elección lo lleva por la salida correcta.
- [ ] Cuando una persona contesta, el flujo se detiene y la conversación sigue con ella.
- [ ] Con una salida obligatoria sin conectar, **Publicar** muestra el problema en el bloque y no publica.
- [ ] Un cambio publicado no cambia las conversaciones que ya estaban en el flujo.
- [ ] **Probar** recorre el borrador sin mandar nada a un canal.

## 13. Rollout
Migración nueva. Sin bandera: la pestaña **Flujos** aparece con `automations.manage`. Dos PR: (1) módulo `flows`, ejecución, reglas y API; (2) constructor con React Flow, aviso en la conversación, guía y E2E.

## 14. Clarificaciones
Decisiones propias aprobadas según la regla de Diego de 2026-12-24 («Continúa automáticamente»), y su pedido de 2026-12-27 (React Flow, arrastrar y soltar, conectores y panel a la derecha al elegir un bloque o una flecha), que aprobó con este diseño el mismo día («Ok perfecto continúa»):
- P: ¿Cómo empieza un flujo? → R: con una regla, para reusar sus eventos y condiciones en lugar de repetirlos en el bloque Inicio.
- P: ¿Qué pasa si una persona contesta? → R: el flujo se detiene, como la IA.
- P: ¿Las corridas en curso toman los cambios? → R: no; cada corrida sigue su versión.
- P: ¿Permiso propio? → R: no; `automations.manage`, porque un flujo se inicia desde reglas.

## 15. Preguntas abiertas
Ninguna.

## 16. Correcciones durante la implementación

PR 1 (servidor):
- Los mensajes que envía un flujo quedan con el actor de automatización y el nombre del flujo como etiqueta (`sender_type` automation, `sender_label` = nombre), en lugar de un remitente `flow` nuevo: el hilo y los reportes ya saben mostrarlo.
- El bloque Acción tiene su propia lista de acciones (etiquetas, equipo, asignar, prioridad, atributo, nota). No acepta resolver, posponer, iniciar otro flujo ni el asistente de IA: el flujo termina con sus propios bloques.
- Preguntar guarda la respuesta en el nombre, el correo o el teléfono del contacto, o en un atributo de la conversación. Guardar en atributos del contacto queda para después.
- La condición sobre respuestas del flujo (`answers.<clave>`) queda para después; la condición evalúa los mismos campos que las reglas.
- Las salidas de una pregunta con opciones usan el id estable de cada opción (más `other` y `timeout`), así renombrar una opción no rompe sus conexiones. Responder con el número "1".."10" elige la opción en esa posición.
- La nota del traspaso es «Nombre del flujo» seguido de una línea `clave: valor` por respuesta.
- Si un mensaje del flujo no se puede enviar, la ejecución termina con el motivo `failed` y la conversación queda pendiente para las personas.
- Un equipo o una persona de otra empresa en un bloque es una referencia desconocida (422), igual que un flujo de otra empresa, sin publicar o archivado en la acción «Iniciar flujo» de una regla.

PR 2 (pantalla):
- Al tocar un bloque en la paleta con otro bloque elegido, el nuevo va a la derecha de este y queda conectado a su primera salida libre; así se arma un menú sin arrastrar flechas. Arrastrar desde la paleta lo deja donde se suelta, sin conectar.
- El bloque Condición edita un grupo de condiciones (todas o alguna) con los campos de las reglas que no leen un mensaje; los grupos anidados quedan para después.
- El guardado es automático, un momento después de cada cambio, con la versión que se leyó; si otra persona cambió el flujo, la pantalla avisa y pide recargar en vez de pisar sus cambios.
- Los problemas que se muestran son los que devolvió el último guardado; publicar los vuelve a calcular.
