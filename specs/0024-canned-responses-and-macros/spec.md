# 0024 · Respuestas predefinidas y macros

**Estado:** Approved · **Módulo dueño:** replies (nuevo; usa conversations por su paquete raíz) · **Depende de:** 0011, 0012, 0014, 0015, 0018, 0019 · **Fecha:** 2026-12-15

> Backlog: línea 0027 `macros-and-canned` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs) (M9, M10, Au5). Las acciones masivas (Cv16) y la «siguiente conversación automática» quedan para una spec propia (ver §15, pregunta 6).
> Referencias: [chatwoot-canned-macros](../../docs/research/chatwoot-canned-macros.md) (análisis de comportamiento de Chatwoot v4.20.3), [chatwoot-issues](../../docs/research/chatwoot-issues.md) #15919, #15250, #13144, [libredesk-gap-analysis](../../docs/research/libredesk-gap-analysis.md) («macros aplicables con un clic»). Solo comportamiento y diseño; no se copia código.

## 1. Problema
Un equipo de soporte contesta las mismas preguntas muchas veces al día: horarios, cómo pagar, cuánto tarda un envío. Hoy en omni cada respuesta se escribe a mano, con errores y tonos distintos según quién responda. Además, cerrar un caso típico son varios clics sueltos: escribir la respuesta, poner la etiqueta, cambiar la prioridad, resolver.

Chatwoot resuelve lo primero con respuestas predefinidas y lo segundo con macros, pero con fallos que no queremos copiar: cualquier agente reescribe las respuestas de toda la cuenta, una macro responde «OK» aunque no haya hecho nada, un doble clic la ejecuta dos veces y la mitad de sus acciones puede aplicarse y la otra mitad no ([análisis](../../docs/research/chatwoot-canned-macros.md) §1–2).

## 2. Objetivos / No objetivos
**Objetivos**
- **Respuestas predefinidas**: un atajo, un título y un texto. Pueden ser **personales** (solo para quien la crea) o **compartidas** (para toda la empresa).
- Insertarlas en el composer escribiendo `/` y buscando por atajo, título o texto. El agente ve el texto final, con las variables ya sustituidas, y lo puede editar antes de enviar.
- **Variables** de una lista cerrada: contacto, agente, bandeja y conversación (§5.3). Sin ejecución de código.
- **Macros**: un nombre y una lista ordenada de acciones (§5.4), personales o compartidas, que se aplican a una conversación con un clic desde el panel derecho o la paleta de comandos.
- Ejecución **atómica por conversación**, **idempotente** y con **resultado visible** por acción. Queda un rastro en la línea de tiempo.
- Ajustes → **Respuestas** y Ajustes → **Macros**, con lista, alta, edición, borrado y vista previa.

**No objetivos** (specs propias)
- Acciones masivas sobre varias conversaciones y «siguiente conversación» al resolver (Cv16).
- Adjuntos en respuestas y en macros. Necesitan copiar el archivo a cada mensaje y su propia política de tamaño.
- Macros que disparan webhooks salientes (no hay webhooks salientes hasta la Fase 5).
- Posponer (`snoozed`) como acción: hoy no hay operación de posponer en la API.
- Reglas automáticas por evento (spec de automatizaciones). Las macros usarán el mismo catálogo de acciones tipadas para que la automatización lo reutilice.
- Carpetas o categorías de respuestas, respuestas por bandeja y traducciones por idioma.

## 3. Actores, tenant y permisos
| Permiso | admin | supervisor | agent |
|---|---|---|---|
| `replies.read`: ver y usar las compartidas y las propias | sí | sí | sí |
| `replies.write_own`: crear, cambiar y borrar las personales propias | sí | sí | sí |
| `replies.manage`: crear, cambiar y borrar las compartidas | sí | sí | no |

Los mismos permisos valen para las macros. Nadie ve las personales de otra persona, ni siquiera un administrador: son herramientas de trabajo de cada uno. Cuando alguien deja la empresa, sus personales se borran con su membresía.

**Aplicar una macro** exige poder hacer cada una de sus acciones sobre esa conversación, con las reglas que ya existen. Por ejemplo, asignar a otra persona sigue la regla de la 0014 y derivar a un equipo la de la 0019. Si una acción no está permitida, la macro **no se aplica** a esa conversación y la respuesta dice qué acción y por qué (§4).

## 4. Flujos
### Insertar una respuesta
1. En el composer el agente escribe `/` al principio de una línea, o pulsa el botón de respuestas.
2. Aparece un menú con las coincidencias. Primero las que tienen un atajo que empieza por lo escrito, después las que tienen el atajo que lo contiene y al final las que lo tienen en el título o en el texto. Las personales van antes que las compartidas con el mismo atajo.
3. Al elegir una, el navegador sustituye las variables con los datos que ya tiene de la conversación y la inserta en el composer.
4. Si una variable no tiene valor (por ejemplo, el contacto no tiene email), queda marcada en el texto y aparece un aviso. Al enviar con variables sin valor se pide confirmación, como en Chatwoot.

### Aplicar una macro
1. En el panel derecho (sección **Macros**) o en la paleta de comandos (`Ctrl/Cmd+K` → «Aplicar macro…»), el agente elige una macro.
2. Se muestra una vista previa de las acciones con los nombres reales («Enviar: Hola Ana, …», «Etiqueta: envío», «Resolver») y un botón **Aplicar**.
3. El navegador manda `POST /api/v1/conversations/{id}/macros/{macro_id}/apply` con una clave de idempotencia generada al abrir la vista previa.
4. El servidor comprueba **todas** las acciones antes de tocar nada: permisos, referencias que existen y que aplican (equipo, persona miembro del inbox), variables con valor, ventana de respuesta del canal y conversación no resuelta si hay un envío.
5. Si todo está bien, aplica todas las acciones en **una transacción**, en orden. Los mensajes se crean como `pending` y se encolan con `InsertTx` en esa misma transacción, igual que un envío normal (0012). Se añade un evento `macro_applied` a la línea de tiempo.
6. La respuesta lista cada acción con `applied` o `unchanged`. `unchanged` significa que ya estaba así, por ejemplo una etiqueta que ya tenía.

### Fallos
- Alguna acción no se puede hacer: `422 macro_not_applicable` con la lista `[{index, action, reason}]`. No se aplica ninguna. El panel lo explica («Ana no es miembro de esta bandeja; quítala de la macro o asígnala a mano»).
- Misma clave de idempotencia: devuelve el resultado de la primera ejecución (`200`), sin aplicar nada otra vez.
- La macro cambió entre la vista previa y Aplicar: `409 macro_changed`. El panel recarga la vista previa.
- Conversación cambiada a la vez por otra persona: se reintenta la transacción una vez; si sigue en conflicto, `409 conversation_changed`.
- El envío falla después en el proveedor: es el mismo fallo de entrega que cualquier mensaje (0012). La macro ya quedó aplicada y el mensaje muestra «No se pudo entregar».

## 5. Reglas de negocio e invariantes
### 5.1 Respuestas predefinidas
- Atajo: 1–32 caracteres, minúsculas, letras, números, `-` y `_`. Título: 1–80. Texto: 1–4096 caracteres.
- Atajo único entre las compartidas de la empresa y único entre las personales de cada persona. Una personal puede usar el mismo atajo que una compartida: en el menú gana la personal.
- Máximo 1000 compartidas por empresa y 200 personales por persona.

### 5.2 Macros
- Nombre: 1–80 caracteres, único dentro de su alcance (compartidas de la empresa, o personales de la persona). Máximo 200 compartidas por empresa y 50 personales por persona.
- De 1 a 10 acciones. Como mucho, un envío al cliente y una nota por macro, para que una macro no se convierta en un envío masivo.
- Las referencias se validan **al guardar**: el equipo existe y la persona es miembro de la empresa. Se vuelven a validar **al aplicar**, porque pueden haber cambiado. Si se borra un equipo, sus macros quedan marcadas «con una acción rota» en la lista hasta que alguien las corrija.

### 5.3 Variables
Sintaxis `{{grupo.campo}}`, con una lista cerrada:
`contact.name`, `contact.first_name`, `contact.last_name`, `contact.email`, `contact.phone`, `agent.name`, `agent.first_name`, `inbox.name`, `conversation.number`.
- `agent` es quien envía, o quien aplica la macro.
- Cualquier otra cosa entre `{{ }}` se rechaza al guardar (`422 unknown_variable`). No hay condicionales, bucles ni filtros.
- En macros, una variable sin valor hace que la macro no se aplique (`reason: variable_missing`). Así no sale nunca un «Hola ,» al cliente sin que nadie lo haya visto.
- El valor sustituido es texto plano. No se interpreta como formato ni como otra variable.

### 5.4 Acciones de una macro
| Acción | Parámetros | Usa |
|---|---|---|
| `send_message` | texto (con variables) | envío normal de 0012, `origin: macro` |
| `add_note` | texto (con variables) | nota interna de 0012 |
| `add_tags` / `remove_tags` | 1–10 etiquetas | etiquetas de 0018 |
| `set_priority` | `none` · `low` · `medium` · `high` · `urgent` | prioridad de 0018 |
| `set_team` | equipo o ninguno | derivación de 0019, con su regla de dueño |
| `assign` | `me` · persona · nadie | asignación de 0014 |
| `resolve` | — | resolver de 0011; si aparece, va siempre al final |

### 5.5 Origen de los mensajes
Un mensaje enviado desde una respuesta predefinida o una macro es un mensaje normal. Su evento lleva `origin` (`composer`, `macro`), así que cualquier regla futura lo ve igual que uno escrito a mano. Es la mejora frente a Chatwoot #15250.

## 6. Concurrencia e idempotencia
- **Aplicar dos veces la misma macro** (doble clic o reintento de red): tabla `macro_applications` con `UNIQUE (tenant_id, idempotency_key)`. La inserción va en la misma transacción que las acciones (`ON CONFLICT DO NOTHING` y luego se lee el resultado guardado).
- **Dos personas cambian la conversación a la vez**: la transacción toma la conversación con `FOR UPDATE` y comprueba `version` (0011). Las acciones usan las operaciones de conversations dentro de esa transacción, que ya garantizan sus invariantes (0014 y 0019).
- **Mensajes**: `client_message_id` derivado de `(idempotency_key, índice de la acción)`, así un reintento no duplica el envío aunque se pierda la respuesta.
- **Editar una macro mientras alguien la aplica**: la macro tiene `version`. La vista previa la manda y el servidor responde `409 macro_changed` si no coincide.
- **Atajos y nombres únicos** con índices únicos parciales (compartidas / personales por persona). Dos altas a la vez con el mismo atajo: una gana y la otra recibe `409 shortcut_taken`.
- **Límites de cantidad** comprobados con la fila de la empresa bloqueada (`FOR UPDATE`), como los equipos de la 0019.

## 7. Contratos
**API (OpenAPI)**, todas con `X-CSRF-Token` las que escriben:
- `GET /api/v1/replies?q=&scope=all|shared|mine`, `POST /api/v1/replies`, `PATCH /api/v1/replies/{id}` (con `version`), `DELETE /api/v1/replies/{id}`.
- `GET /api/v1/macros`, `POST /api/v1/macros`, `GET|PATCH|DELETE /api/v1/macros/{id}`.
- `POST /api/v1/conversations/{id}/macros/{macro_id}/preview`: acciones con las variables ya resueltas para esa conversación, y lo que no se podría aplicar. No cambia nada.
- `POST /api/v1/conversations/{id}/macros/{macro_id}/apply` con `{idempotency_key, macro_version}`: `200` con el resultado por acción. Errores: `403 forbidden`, `404`, `409 macro_changed`, `409 conversation_changed`, `409 conversation_resolved` (si envía o anota sin `resolve` antes), `422 macro_not_applicable`.
- Errores de alta y edición: `409 shortcut_taken`, `409 name_taken`, `409 version_conflict`, `422 unknown_variable`, `422 invalid_action`, `422 limit_reached`.

**Eventos**: `conversation.macro_applied` (tenant, conversación, macro, actor, acciones aplicadas; sin el texto de los mensajes). Los cambios de cada acción emiten sus eventos de siempre (`message.created`, `conversation.tags_changed`…), con el mismo `causation_id`.

**Tiempo real**: los eventos que ya existen para mensajes, etiquetas, prioridad, equipo, dueño y estado. Las respuestas y macros compartidas emiten `replies.changed` y `macros.changed` para que el menú del composer se actualice sin recargar.

## 8. Datos
- `canned_replies(tenant_id, id, owner_user_id NULL, shortcut, title, body, version, created_by, updated_by, created_at, updated_at)`. `owner_user_id` nulo = compartida. Índices únicos parciales `(tenant_id, shortcut) WHERE owner_user_id IS NULL` y `(tenant_id, owner_user_id, shortcut) WHERE owner_user_id IS NOT NULL`. FK `(tenant_id, owner_user_id)` a `memberships` `ON DELETE CASCADE`. Índice trigram en `shortcut`, `title` y `body` solo si la búsqueda lo necesita (con el límite de 1000 basta un `ILIKE`). RLS.
- `macros(tenant_id, id, owner_user_id NULL, name, actions jsonb, version, created_by, updated_by, created_at, updated_at)`. Las acciones se validan en Go contra el catálogo tipado de §5.4. En la BD, un `CHECK (jsonb_typeof(actions) = 'array' AND jsonb_array_length(actions) BETWEEN 1 AND 10)`. Mismos índices únicos parciales, FK y RLS.
- `macro_applications(tenant_id, id, idempotency_key, macro_id, conversation_id, actor_user_id, result jsonb, created_at)`. `UNIQUE (tenant_id, idempotency_key)`. Se borran a los 30 días con un trabajo diario.
- `conversation_events.kind` admite `macro_applied` (con `target_id` = macro).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Respuesta predefinida | `canned_responses(account_id, short_code, content)`, sin dueño | `canned_replies` con título y `owner_user_id` (personal o compartida) | En Chatwoot cualquier agente reescribe las de todos y no hay personales |
| Permisos de respuestas | sin autorización en el controlador | `replies.manage` para las compartidas | Que un agente no cambie lo que envía todo el equipo |
| Macro | `macros(actions jsonb, visibility personal/global)` | igual, con `version` y acciones tipadas validadas al guardar | Parámetros rotos fallaban en silencio (#15919) |
| Ejecución | job asíncrono, 200 sin resultado, acciones sueltas | en la petición, una transacción, resultado por acción | Atomicidad y resultado visible |
| Doble ejecución | posible | `macro_applications` con clave de idempotencia | Un doble clic no envía dos mensajes |
| Rastro | ninguno en la conversación | evento `macro_applied` en la línea de tiempo | Saber quién aplicó qué |

## 9. UX
Diseño con el estilo de libredesk; comportamiento de Chatwoot con las mejoras de arriba.
- **Composer**: `/` abre el menú (teclado: flechas, Enter, Esc). Cada fila muestra atajo, título y las primeras palabras, con la marca «Personal» o «Equipo». Sin resultados: «Sin respuestas que coincidan» con un enlace «Crear respuesta». Las variables sin valor se resaltan en el texto.
- **Panel derecho → Macros**: lista corta (personales primero), buscador si hay más de 8. Al pulsar una se abre la vista previa con **Aplicar**. Tras aplicarla, un aviso «Macro aplicada: 4 acciones» con el detalle.
- **Paleta de comandos**: «Aplicar macro…» y «Insertar respuesta…».
- **Ajustes → Respuestas**: tabla con atajo, título, alcance y quién la cambió por última vez, filtro «Todas / Del equipo / Mías» y formulario con un selector de variables y vista previa con datos de ejemplo.
- **Ajustes → Macros**: lista y editor de acciones (añadir, quitar y reordenar), con la marca «Acción rota» si una referencia dejó de existir.
- Estados de carga, vacío y error en cada pantalla, todo en es/en. Un agente ve el botón «Nueva» solo para las personales.

## 10. Observabilidad y auditoría
- Métricas: `omni_macro_applications_total{result=applied|not_applicable|duplicate}` y `omni_replies_inserted_total` (lo envía el composer con el resto de la telemetría de uso, sin contenido).
- Logs sin el texto de respuestas ni mensajes: ids, acción y motivo.
- Auditoría: alta, cambio y borrado de compartidas (respuestas y macros) en el registro de la empresa.

## 11. Tests
- **Unitarios**: plantillas (variables conocidas, desconocidas, sin valor, valores que parecen variables o con formato), validación del catálogo de acciones y orden de `resolve`.
- **Integración**: CRUD con permisos por rol; aplicar cada acción; macro no aplicable sin efectos parciales; envío fuera de la ventana de 24 h de WhatsApp → `macro_not_applicable` (`reply_window_closed`).
- **Concurrencia**: 5 «Aplicar» a la vez con la misma clave → una ejecución, un mensaje; dos macros distintas a la vez sobre la misma conversación → resultado coherente; dos altas con el mismo atajo → una `201` y una `409`.
- **Aislamiento** (`tests/isolation`): operaciones nuevas y tablas `canned_replies`, `macros` y `macro_applications`; una persona no ve las personales de otra; una macro no aplica sobre una conversación de otro tenant ni de un inbox sin acceso.
- **E2E**: crear una respuesta compartida, insertarla con `/` y enviarla; crear una macro (mensaje + etiqueta + resolver), aplicarla y ver el resultado en la línea de tiempo.

## 12. Criterios de aceptación
- [ ] Dado un agente, cuando escribe `/hor` en el composer, entonces ve la respuesta con atajo `horario` arriba y al insertarla ve el nombre del contacto ya puesto.
- [ ] Dado un agente, cuando intenta cambiar una respuesta compartida, entonces recibe `403`.
- [ ] Dada una macro con «Enviar», «Etiqueta» y «Resolver», cuando se aplica, entonces hay 1 mensaje, la etiqueta, la conversación resuelta y un evento `macro_applied`, todo o nada.
- [ ] Dado un doble clic en Aplicar, entonces sale un solo mensaje.
- [ ] Dada una macro que asigna a alguien que no es miembro de la bandeja, entonces no se aplica nada y el motivo aparece en pantalla.
- [ ] Dada una variable sin valor en una macro, entonces no se envía nada al cliente.

## 13. Rollout
Sin flag: no cambia nada hasta que alguien crea una respuesta o una macro. Migración nueva compatible hacia atrás. Textos de ajustes en `lazy-texts` para no pasar el presupuesto del bundle inicial.

## 14. Clarificaciones
- **2026-12-14 (Diego):** antes de cada spec se analiza cómo lo hace Chatwoot. Análisis en [chatwoot-canned-macros](../../docs/research/chatwoot-canned-macros.md).
- **2026-12-15 (Diego):** aprobó las 6 recomendaciones de §15 («Para las dos»): compartidas gestionadas por administración y supervisión; respuestas personales y compartidas; una variable sin valor no deja aplicar la macro; todo o nada con el motivo; las acciones de la lista; acciones masivas en una spec propia.

## 15. Preguntas abiertas (decididas el 2026-12-15 con la recomendación)
1. **Quién gestiona las respuestas compartidas.** Opciones: cualquiera (como Chatwoot); administración y supervisión; solo administración. **Recomiendo administración y supervisión**, y que cada agente tenga sus personales: así nadie reescribe lo que envía el equipo y el supervisor, que es quien conoce las respuestas, no depende del administrador.
2. **Respuestas personales.** Opciones: solo compartidas; compartidas y personales. **Recomiendo las dos**: cada agente tiene sus frases y no deberían llenar la lista de todos.
3. **Variable sin valor en una macro.** Opciones: enviar con el hueco vacío; no aplicar la macro en esa conversación. **Recomiendo no aplicarla y decir qué falta**: el agente no ve el texto antes de que salga, así que no debe salir un «Hola ,» sin que nadie lo revise. En el composer sí se puede enviar tras confirmar, porque el agente lo ve.
4. **Macros: todo o nada, o lo que se pueda.** Opciones: aplicar las acciones posibles y saltar el resto (Chatwoot); todo o nada. **Recomiendo todo o nada con el motivo exacto**: una macro a medias (resuelta pero sin la respuesta, por ejemplo) es peor que ninguna.
5. **Acciones de la primera versión.** **Recomiendo** enviar mensaje, nota, añadir y quitar etiquetas, prioridad, equipo, asignar (a mí, a alguien o a nadie) y resolver. Adjuntos, posponer y webhooks quedan fuera hasta tener sus piezas.
6. **Acciones masivas** (resolver, asignar, etiquetar o aplicar una macro a varias conversaciones desde la lista). Opciones: incluirlas aquí; spec propia justo después. **Recomiendo spec propia justo después**: necesitan selección múltiple en la lista y resultado parcial por conversación, y así este PR queda revisable.

## 16. Notas de implementación (2026-12-15)
- **Errores de aplicar.** Lo que impide aplicar la macro en esa conversación (conversación resuelta, ventana de 24 h cerrada, persona que no es miembro, equipo borrado, variable sin valor, sin permiso…) responde `422 macro_not_applicable` con un error por acción (`actions.<i>` y su motivo), también `conversation_resolved`. No hay `409 conversation_changed`: la conversación se bloquea con `FOR UPDATE` durante toda la aplicación, así que no puede cambiar a mitad. `409 macro_changed` sigue igual.
- **Mensajes de una macro.** El `client_message_id` sale de un hash de la clave de idempotencia y el índice de la acción, así un reintento no duplica el envío. El origen queda en el evento `macro_applied` de los eventos de la conversación (API); la pantalla todavía no muestra esos eventos, y los mensajes no llevan un campo de origen ni `causation_id`.
- **Composer.** El menú `/` lee la lista de respuestas una vez y la guarda un minuto; se refresca al crear, editar o borrar desde la misma pestaña. Los eventos `replies.changed` y `macros.changed` en tiempo real quedan para después.
- **Ajustes.** La tabla de respuestas muestra atajo, título, alcance y fecha del último cambio, pero no quién lo hizo. La marca «Acción rota» del editor de macros queda para después: hoy la vista previa dice qué acción falla y por qué antes de aplicar.
- **Métricas.** `omni_macro_applications_total` y `omni_replies_inserted_total` quedan para cuando exista la telemetría de uso del composer. Los cambios de compartidas se registran en el log de auditoría sin el texto.
- **Peso de la primera carga.** Las piezas que la bandeja usa (menú `/`, panel de macros, vista previa) y el adaptador HTTP de respuestas se cargan bajo demanda, y el adaptador de conversaciones también. La carga inicial queda en 248.5 KB gzip, por debajo de main.
- **E2E.** El recorrido está en `e2e/whatsapp.spec.ts`, después del de WhatsApp, porque necesita una conversación y el Meta falso tiene un solo número.
- **Guía de prueba local:** [docs/guides/replies/README.md](../../docs/guides/replies/README.md).
