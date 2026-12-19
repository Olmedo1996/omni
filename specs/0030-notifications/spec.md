# 0030 · Notificaciones para los agentes

**Estado:** Approved · **Módulo dueño:** `notifications` (nuevo), con cambios en `conversations`, `realtime`, `identity` (correo) y web · **Fecha:** 2026-12-19

## 1. Problema

Hoy un agente solo se entera de lo que pasa si tiene la lista de conversaciones a la vista. Si le asignan una conversación, si el cliente le contesta en una conversación suya o si entra una conversación nueva en su bandeja mientras está en otra pestaña o lejos del ordenador, nada se lo dice. Con la asignación automática (0027) es peor: el sistema le da trabajo y no le avisa.

En atención al cliente un aviso que llega tarde es un cliente esperando. Las herramientas del rubro tienen un centro de avisos, preferencias por tipo de aviso y avisos fuera de la pestaña (correo y push del navegador).

Cómo lo hace Chatwoot y qué le falla: [docs/research/chatwoot-notifications.md](../../docs/research/chatwoot-notifications.md). Lo principal: crea avisos duplicados y los borra después con otro job (con carreras), comprueba «ya avisé» antes de crear sin restricción única, manda el correo al instante aunque el agente esté mirando la pantalla y manda push aunque el panel esté abierto.

Backlog: N1 (centro de notificaciones), N2 (tipos), N3 (preferencias por tipo y medio), N4 (push web). Spec 0030 del índice de [0000](../0000-mvp-scope/spec.md).

## 2. Objetivos / No objetivos

**Objetivos**
- Un **centro de notificaciones** en el panel: campana con el número de avisos sin leer y una lista de avisos de la empresa activa.
- Avisos de: conversación **asignada a mí**, **mensaje nuevo** en una conversación mía, **conversación nueva** sin asignar en una de mis bandejas y **mención** en una nota (P1, P2).
- **Un aviso por persona y conversación**, que se actualiza con lo último que pasó y cuántas cosas pasaron (P3).
- Leer la conversación marca su aviso como leído, en todos los dispositivos.
- **Preferencias** por persona y empresa: para cada tipo de aviso, si sale en el panel, por correo y por push.
- **Correo** con espera: solo si el aviso sigue sin leer pasados unos minutos, y uno por conversación hasta que la leas (P4).
- **Push del navegador** con VAPID, sin el texto del mensaje, que no se muestra si el panel está a la vista (P5).
- **Sonido** y número de avisos en el título de la pestaña (P6).
- Avisos solo de conversaciones que la persona puede ver, comprobado al crear, al listar y antes de mandar correo o push.
- Retención: 30 días y como mucho 300 avisos por persona y empresa (P7).
- **Instalar el panel como app** (PWA) en el celular y el escritorio, con el mismo service worker del push (§9.1, pedido de Diego el 2026-12-19).
- **Ícono del canal** (WhatsApp, Telegram, widget web y, cuando exista, correo) en cada fila de la lista de conversaciones (§9.2, pedido de Diego el 2026-12-19).

**No objetivos** (cada uno con su sitio)
- Avisos de SLA incumplido: con la spec de SLA (0029 del índice).
- Avisos de reglas automáticas: con la spec de automatizaciones (0028 del índice).
- Posponer un aviso (Chatwoot lo tiene). Ver P8.
- Apps móviles nativas y push a móviles (N6).
- Avisos de salud de conexión: siguen como en [0023](../0023-connection-health/spec.md) (correo a los admins). No se duplican en el centro.
- Resumen diario por correo.
- Avisos a visitantes del widget o a contactos: ya existe el aviso por correo al visitante de [0028](../0028-web-widget/spec.md).
- Menciones de equipos (Chatwoot expande un equipo a sus miembros): solo personas.
- Uso sin conexión: la PWA no guarda conversaciones en el dispositivo; sin red muestra una página que lo explica.

## 3. Actores, tenant y permisos

- **Persona del equipo** (agente o admin) de la empresa activa: recibe sus avisos, los lee, cambia sus preferencias y activa el push en su navegador. Cada persona ve **solo sus avisos**; la persona sale de la sesión, nunca del payload.
- **Quien causa el aviso** (otro agente, el cliente, la asignación automática): no hace nada nuevo. Nunca se avisa a quien causó el cambio (asignarse a uno mismo, escribir en una conversación propia, mencionarse).
- **Admin**: no configura nada en esta spec. Las preferencias son de cada persona.
- Todo aviso, preferencia y suscripción push lleva `tenant_id`, que sale de la sesión validada. Un navegador suscrito en la empresa A no recibe pushes de la empresa B salvo que también se suscriba en B (§5.9).
- **Acceso**: un aviso existe solo si la persona puede ver la conversación (miembro de la bandeja o admin, las mismas reglas que leer mensajes). Si pierde el acceso, el aviso deja de listarse y no sale correo ni push. Si deja la empresa, sus avisos, preferencias y suscripciones de esa empresa se borran.
- Un aviso ajeno o inexistente responde 404.

## 4. Flujos

### Principal: me asignan una conversación
1. Otra persona me asigna una conversación, o lo hace la asignación automática (0027). En la **misma transacción** del cambio se encola con `InsertTx` el job `notifications.fanout` con el evento de asignación (id del evento de conversación, conversación, asignado, autor).
2. El job, en una transacción, comprueba que yo pueda ver la conversación y que mis preferencias tengan el tipo «asignada» activo en algún medio, y hace el upsert de mi aviso de esa conversación (§5.2). Emite `notification.changed` solo para mí.
3. Si tengo el push activo para ese tipo, se encola `notifications.push`. Si tengo el correo activo, se encola `notifications.email` para dentro de unos minutos (P4).
4. Mi campana suma uno y, si la pestaña está oculta, suena (P6). El push aparece si no tengo el panel a la vista.
5. Abro la conversación: se marca leída (`MarkRead` de hoy) y, en la misma transacción, su aviso pasa a leído. La campana baja en todos mis dispositivos.

### Principal: el cliente escribe en una conversación mía
1. Entra el mensaje (ingesta de hoy). En la misma transacción se encola `notifications.fanout` con el mensaje.
2. El job avisa al asignado, si lo hay y no es quien escribió. Si ya tenía un aviso sin leer de esa conversación, lo actualiza: motivo «mensaje nuevo», suma uno a la cuenta, nueva hora (§5.2).
3. Lo mismo cuando otra persona responde al cliente en una conversación mía (un admin, por ejemplo). Las notas no avisan, salvo menciones (P2).

### Principal: entra una conversación nueva sin asignar
1. Se crea la conversación. En la misma transacción se encola `notifications.fanout`.
2. El job avisa a los miembros de la bandeja que tengan el tipo «conversación nueva» activo en algún medio (apagado por defecto). Si la asignación automática la asigna en el mismo momento, el asignado recibe «asignada» y los demás no reciben nada (§5.4).

### Principal: me mencionan en una nota (P2)
1. Una persona escribe una nota con `@` y me elige de la lista (personas con acceso a la conversación).
2. La nota se guarda con los ids mencionados. En la misma transacción se encola `notifications.fanout`.
3. Recibo un aviso «te mencionaron» aunque la conversación no sea mía.

### Principal: activar el push en este navegador
1. En Perfil → Notificaciones pulso «Activar avisos en este navegador». El navegador pide permiso.
2. Con permiso, el panel registra el service worker, se suscribe con la clave pública VAPID del servidor y manda la suscripción a `POST /api/v1/notifications/push-subscriptions`.
3. El servidor valida el endpoint (§5.9) y guarda la suscripción para esta persona y esta empresa.

### Alternativos y de fallo
- **Sin acceso** a la conversación al crear el aviso: no se crea. Al listar, se ocultan los de conversaciones sin acceso.
- **El correo no está verificado**: no sale correo; el aviso sigue en el panel.
- **El aviso se leyó antes de la espera del correo**: no sale correo.
- **SMTP no configurado o falla**: el job reintenta con el backoff de River; el aviso sigue en el panel. Nunca se reintenta un correo ya enviado (§6).
- **El servicio de push responde 404 o 410**: la suscripción se borra. 429 o error de red: reintento con backoff. Otro 4xx: se descarta sin reintentar.
- **VAPID sin configurar**: el push no está disponible; el botón no se muestra y la API de suscripción responde 409 `push_not_configured`.
- **El navegador no tiene push** (o está en HTTP fuera de localhost): el botón explica que este navegador no puede recibir avisos.
- **La persona quita el permiso en el navegador**: el siguiente envío falla con 410 y la suscripción se borra.
- **Muchos mensajes seguidos**: un solo aviso por conversación, con la cuenta; un solo correo hasta que la lea; el push de una conversación reemplaza al anterior en el sistema operativo (misma etiqueta).
- **La conversación se borra** o el contacto se fusiona: el aviso se borra con ella (FK en cascada).
- **El contacto está bloqueado**: sin avisos de mensaje nuevo ni de conversación nueva; las menciones sí.

## 5. Reglas de negocio e invariantes

1. **Tipos** (motivos): `assigned`, `new_message`, `new_conversation`, `mention` (P1, P2).
2. **Un aviso por persona y conversación** (P3): `UNIQUE (tenant_id, user_id, conversation_id)`. Un evento nuevo hace upsert: el motivo pasa a ser el del evento, `count` suma uno (o vuelve a 1 si estaba leído), `last_activity_at` es la hora del evento, `read_at` vuelve a nulo y, si estaba leído, `unread_since` pasa a la hora del evento.
3. **Prioridad del motivo**: si el aviso está sin leer y el motivo actual es `assigned` o `mention`, un `new_message` posterior no lo cambia (solo suma la cuenta), para que no se pierda «te asignaron» bajo «mensaje nuevo».
4. **Nunca a quien causó el evento**: quien asigna, escribe o menciona no recibe aviso por eso. «Tomar» (claim) no avisa a nadie.
5. **Conversación nueva y asignada a la vez**: si la conversación ya tiene asignado cuando corre el job de `new_conversation`, solo se avisa al asignado (como `assigned`, si su evento no lo hizo ya).
6. **Preferencias**: por persona, empresa y tipo, tres medios: panel, correo y push. Sin fila, valen los valores por defecto (§8). Si un tipo está apagado en el panel **y** en los otros medios, no se crea el aviso. Si solo está apagado en el panel, se crea marcado como leído y sale por correo o push. (Con el panel apagado no suena ni suma en la campana.)
7. **Leer**: marcar la conversación leída hasta el último mensaje marca leído su aviso. «Marcar todo leído» marca todos los avisos de la persona en la empresa. «Marcar no leído» vuelve a poner el aviso sin leer sin cambiar su hora. Ninguna de las dos toca `conversation_reads`.
8. **Correo** (P4): se encola con espera de `NOTIFY_EMAIL_DELAY` (5 minutos por defecto). Al correr, sale solo si: el aviso sigue sin leer, `emailed_at` es anterior a `unread_since` (un correo por periodo sin leer), la persona tiene el correo verificado, el tipo sigue activo por correo y la persona sigue pudiendo ver la conversación. El correo lleva el motivo, el número de conversación, el nombre del contacto, la bandeja y un enlace a la conversación. **No lleva el texto de los mensajes** (P5).
9. **Push** (P5): se manda a las suscripciones de la persona **en esa empresa**. El contenido es el motivo y el número de conversación con el nombre del contacto, la etiqueta `conversation:{id}` (reemplaza el anterior de la misma conversación) y la ruta de la conversación. Sin el texto de los mensajes. El service worker no muestra el aviso si hay una ventana del panel enfocada. Solo se aceptan endpoints HTTPS de servicios de push conocidos (Google, Mozilla, Microsoft, Apple); `PUSH_ALLOW_ANY_ENDPOINT=true` lo desactiva para pruebas locales y E2E. Como mucho 10 suscripciones por persona y empresa; la más vieja se reemplaza.
10. **Acceso**: se comprueba al crear el aviso, al listarlo y antes de cada correo y push.
11. **Retención** (P7): un barrido diario borra los avisos con `last_activity_at` de más de 30 días y deja como mucho 300 por persona y empresa (los más recientes).
12. **Menciones** (P2): solo en notas; como mucho 10 personas por nota; solo personas de la empresa con acceso a la conversación (si no, 422 `invalid_mention`). Mencionarse a uno mismo no avisa.
13. Los avisos nunca guardan texto de mensajes: solo ids, motivo, cuenta y horas.

## 6. Concurrencia e idempotencia

- **Fan-out repetido** (River reintenta, o el mismo evento llega dos veces): cada aviso guarda `last_event_id` (id del mensaje o del evento de conversación). El upsert hace `ON CONFLICT (tenant_id, user_id, conversation_id) DO UPDATE … WHERE notifications.last_event_id IS DISTINCT FROM EXCLUDED.last_event_id`: repetir el job no suma la cuenta ni cambia nada.
- **Dos eventos a la vez para la misma persona y conversación** (dos mensajes seguidos): dos upserts sobre la misma fila; PostgreSQL los serializa con el bloqueo de fila. La cuenta queda en 2.
- **Leer mientras llega un mensaje**: marcar leído hace `UPDATE … SET read_at = now() WHERE … AND last_seq <= $seq` (el aviso guarda la posición del último mensaje que avisó). Un mensaje que llega después de lo leído deja el aviso sin leer.
- **Correo duplicado**: el job de correo es único en River por `(notification_id, unread_since)`. Antes de enviar, en una transacción corta, marca `emailed_at = now()` con `UPDATE … WHERE emailed_at < unread_since RETURNING`; si no devuelve fila, otro job ya lo mandó. El envío SMTP va fuera de la transacción. Si falla después de marcar, se reintenta el envío sin volver a marcar (el job guarda que ya marcó). Si el proceso muere entre marcar y enviar, ese correo se pierde: preferimos perder un correo a mandar dos.
- **Push**: job único en River por `(notification_id, last_event_id)`; llamadas HTTP fuera de transacción; una suscripción caducada se borra con `DELETE … WHERE id = $id`.
- **Suscripción repetida**: `UNIQUE (tenant_id, endpoint_hash)`; volver a suscribir el mismo navegador actualiza sus claves (`ON CONFLICT DO UPDATE`).
- **Preferencias**: `PUT` reemplaza todas las filas de la persona en una transacción; la última escritura gana (es un formulario personal).
- **Retención y fan-out a la vez**: el barrido borra por `last_activity_at` y por posición; un aviso que se actualiza en ese momento tiene `last_activity_at` reciente y no entra en el corte.

## 7. Contratos

### API (todas con sesión y empresa activa; mutaciones con `X-CSRF-Token`)
- `GET /api/v1/notifications?status=unread|all&cursor=` → `{items: [{id, conversation_id, conversation_number, inbox_id, contact_name, reason, count, read, actor: {type, id, name}|null, last_activity_at}], next_cursor}`. Orden por `last_activity_at` desc, `id` desc; 20 por página. Solo conversaciones que la persona puede ver.
- `GET /api/v1/notifications/unread-count` → `{count}` (tope 99 en la vista; la API da el número real hasta 1000).
- `POST /api/v1/notifications/{id}/read` y `/unread` → 204. 404 si no es de la persona.
- `POST /api/v1/notifications/read-all` → 204.
- `GET /api/v1/notifications/preferences` → `{types: {assigned: {in_app, email, push}, …}, sound: {mode: off|mine|all, always: bool}}`.
- `PUT /api/v1/notifications/preferences` → mismo cuerpo. 422 `invalid_preferences` si falta un tipo o sobra uno.
- `GET /api/v1/notifications/push-config` → `{public_key}` o `{public_key: null}` si no hay VAPID.
- `POST /api/v1/notifications/push-subscriptions` `{endpoint, keys: {p256dh, auth}}` → 204. 409 `push_not_configured`; 422 `invalid_push_endpoint` (host no permitido, no HTTPS, claves mal formadas). Límite de peticiones por persona.
- `DELETE /api/v1/notifications/push-subscriptions` `{endpoint}` → 204 (también si no existía).
- (P2) `POST /conversations/{id}/messages` con `kind: note` acepta `mention_ids` (hasta 10). 422 `invalid_mention`. Los mensajes de nota devuelven `mention_ids`.

### Eventos realtime
- `notification.changed` `{v, type, at}`: va **solo a la persona** del aviso (nuevo campo de enrutado `user_id` en el bus, que no se manda al cliente). El cliente vuelve a pedir el contador y, si la lista está abierta, la lista. No lleva ids de conversación para que un aviso no se cuele en otra pestaña con otra empresa activa: el enrutado comprueba empresa y persona.

### Jobs (River)
- `notifications.fanout` (cola `notifications`): un evento → avisos. Idempotente (§6).
- `notifications.email` (cola `notifications`, programado con espera).
- `notifications.push` (cola `notifications`).
- `notifications.sweep` (periódico, diario): retención.

## 8. Datos

- `notifications`: `id`, `tenant_id`, `user_id`, `conversation_id`, `reason` (`assigned | new_message | new_conversation | mention`), `count` (≥ 1), `actor_type` (`user | contact | system`), `actor_id` (nulo para el sistema), `last_event_id`, `last_seq` (posición del último mensaje avisado, 0 si no hubo mensaje), `read_at`, `unread_since`, `emailed_at`, `last_activity_at`, `created_at`, `updated_at`.
  - `UNIQUE (tenant_id, user_id, conversation_id)`.
  - Índices: `(tenant_id, user_id, last_activity_at DESC, id DESC)` para la lista; parcial `WHERE read_at IS NULL` para el contador.
  - FK a la conversación y a la persona con `ON DELETE CASCADE`. RLS por tenant como las demás tablas.
- `notification_preferences`: `tenant_id`, `user_id`, `reason`, `in_app`, `email`, `push`; PK `(tenant_id, user_id, reason)`. Sin fila, los valores por defecto:

  | Tipo | Panel | Correo | Push |
  |---|---|---|---|
  | Asignada | sí | sí | sí |
  | Mensaje nuevo | sí | no | sí |
  | Conversación nueva | no | no | no |
  | Mención | sí | sí | sí |

- `notification_settings`: `tenant_id`, `user_id`, `sound_mode` (`off | mine | all`, por defecto `mine`), `sound_always` (por defecto falso: solo con la pestaña oculta); PK `(tenant_id, user_id)`.
- `push_subscriptions`: `id`, `tenant_id`, `user_id`, `endpoint_hash` (SHA-256 del endpoint), `endpoint`, `p256dh`, `auth` (endpoint y claves cifrados con `credcrypt`, porque con ellos cualquiera puede mandar pushes a ese navegador), `user_agent` (familia del navegador, para que la persona reconozca sus dispositivos), `created_at`, `last_used_at`. `UNIQUE (tenant_id, endpoint_hash)`.
- (P2) `messages.mention_ids uuid[]` (nulo salvo en notas con menciones).
- Al salir una persona de la empresa: se borran sus filas de las cuatro tablas en esa empresa, en la misma transacción que la baja.
- Configuración nueva: `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` (las genera `omni config secrets`; sin ellas no hay push), `NOTIFY_EMAIL_DELAY` (5m), `PUSH_ALLOW_ANY_ENDPOINT` (falso).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Aviso | `notifications`: persona, cuenta, tipo, actor principal y secundario polimórficos, leído, pospuesto, meta (`app/models/notification.rb:1-28`) | Una fila por persona y conversación con motivo, cuenta y último evento | Sin duplicados ni job que borre los viejos |
| Tipos | 9 tipos en un entero (`notification.rb:38-48`) | 4 motivos en texto con `CHECK` | Legible en la base; SLA y llamadas, con sus specs |
| Preferencias | Dos máscaras de bits por persona y cuenta (`app/models/notification_setting.rb`) | Una fila por tipo con tres booleanos (panel, correo, push) | Se puede apagar también en el panel; consultable sin bits |
| Correo | Inmediato (`notification.rb:157-166`) | Con espera y uno por periodo sin leer | Menos correos inútiles |
| Push | Endpoint y claves en `jsonb` en claro (`app/models/notification_subscription.rb`) | Cifrados, por empresa, con tope por persona | El endpoint con sus claves permite mandar pushes |
| Deduplicar | Comprobar y crear; borrar duplicados en otro job (`remove_duplicate_notification_job.rb`) | `UNIQUE` + `ON CONFLICT` con `last_event_id` | Corrección en PostgreSQL (CLAUDE.md) |

Fuente: [docs/research/chatwoot-notifications.md](../../docs/research/chatwoot-notifications.md).

## 9. UX

Diseño como libredesk: discreto, sin modales para lo cotidiano.

- **Campana** en la barra lateral, junto al perfil, con el número de avisos sin leer (99+ si hay más). Atajo: `g` `n` abre el centro. El número y el título de la pestaña («(3) Omni») se actualizan con `notification.changed`. La campana y el contador van en la carga inicial (pequeños); la lista y la página de preferencias se cargan aparte (presupuesto de 250 KB: hoy 249,5 KB).
- **Centro** (panel lateral que se abre desde la campana): pestañas «Sin leer» y «Todas»; cada fila muestra el icono del motivo, «#12 · Nombre del contacto», el motivo («Te asignaron esta conversación», «3 mensajes nuevos», «Conversación nueva en Soporte», «Ana te mencionó»), la bandeja y la hora relativa, con un punto si está sin leer. Clic: abre la conversación y la marca leída. Menú de la fila: «Marcar como no leída» / «Marcar como leída». Arriba: «Marcar todo como leído». Estados: cargando, vacío («No tienes avisos»), error con reintento.
- **Perfil → Notificaciones** (página nueva):
  - Tabla de tipos por medio (panel, correo, push) con casillas.
  - Push: «Activar avisos en este navegador» / «Desactivar en este navegador», con el estado del permiso. Si el servidor no tiene VAPID o el navegador no puede, un texto explica por qué.
  - Sonido: «Sonar con avisos de» (ninguno, mis conversaciones, todos) y «Sonar aunque la pestaña esté a la vista». Botón «Probar sonido».
  - Si el correo no está verificado, un aviso con enlace a verificarlo.
- **Sonido** (P6): un sonido corto al llegar un aviso nuevo que cumpla las preferencias; solo con la pestaña oculta salvo la opción «siempre». Una vez por aviso, sin repetición.
- **Notas con mención** (P2): en el editor de notas, `@` abre una lista de personas con acceso a la conversación (filtrable con el teclado, como el menú `/` de respuestas guardadas). La nota muestra la mención resaltada.
- i18n es/en; nada de texto literal en `.tsx`.

### 9.1 Instalar el panel (PWA)
- El panel publica un **manifiesto** (`/manifest.webmanifest`): nombre «Omni», iconos de 192 y 512 px (y uno enmascarable), color de tema, `display: standalone` y `start_url: /`. Con el manifiesto y el service worker, Chrome, Edge y Android ofrecen «Instalar app»; en iPhone y iPad se instala desde «Compartir → Añadir a pantalla de inicio» (y desde ahí recibe pushes, iOS 16.4 o posterior).
- Un botón **«Instalar Omni»** en el menú del perfil aparece solo cuando el navegador lo permite (evento `beforeinstallprompt`) y desaparece al instalar. En iPhone, el mismo lugar muestra los pasos para añadirlo a la pantalla de inicio.
- El **service worker** (`/sw.js`) es uno solo para el push y la instalación. Solo guarda en caché los archivos estáticos con huella del build (JS, CSS, iconos), nunca respuestas de la API ni datos de conversaciones. Sin red, muestra una página corta que dice que Omni necesita conexión.
- Una versión nueva del panel activa su service worker al recargar; el panel avisa «Hay una versión nueva» con un botón para recargar.
- Referencia: Chatwoot publica un manifiesto y un service worker solo para push (`public/manifest.json`, `public/sw.js @v4.20.3`).

### 9.2 Ícono del canal en la lista de conversaciones
- Cada fila de la lista muestra un ícono pequeño del canal de su bandeja (WhatsApp, Telegram, widget web; correo cuando exista el canal) junto al nombre del contacto, con el nombre de la bandeja como texto accesible y como ayuda al pasar el ratón. Como en libredesk y en la tarjeta de conversación de Chatwoot (`components-next/Conversation/ConversationCard/ConversationCard.vue:53 @v4.20.3`).
- El canal sale de la bandeja (que el panel ya tiene cargada), sin cambios en la API de conversaciones.
- Los íconos son SVG pequeños dentro del bundle; si no caben en el presupuesto de 250 KB de la carga inicial, se compensa moviendo otra pieza a carga diferida.

## 10. Observabilidad y auditoría

- Métricas: `omni.notifications.created{reason}`, `omni.notifications.updated{reason}`, `omni.notifications.email{result=sent|skipped_read|skipped_unverified|skipped_pref|skipped_access|failed}`, `omni.notifications.push{result=sent|expired|failed|rate_limited}`, `omni.notifications.swept`.
- Logs: ids de aviso, persona, conversación y motivo. Nunca texto de mensajes, direcciones de correo, endpoints ni claves push.
- Spans en los tres jobs y en el envío push.
- Auditoría: no (las preferencias son personales y los avisos no cambian datos de negocio).

## 11. Tests

- **Unitarios** (dominio): matriz de quién recibe qué por evento (asignar, autoasignar, tomar, mensaje del cliente, respuesta de otro agente, nota, mención, conversación nueva con y sin asignado, contacto bloqueado); prioridad del motivo; reglas del correo (leído, ya enviado en este periodo, sin verificar, preferencia, acceso); validación de endpoints push.
- **Integración**: asignar → aviso y `notification.changed` solo para el asignado; leer la conversación → aviso leído; correo con espera contra Mailpit (sale una vez; no sale si se lee antes); push contra un servicio push falso (cifrado RFC 8291 verificable, 410 borra la suscripción); preferencias por defecto y cambiadas; baja de la empresa borra los avisos.
- **Concurrencia**: el mismo fan-out dos veces a la vez → cuenta 1; 20 mensajes en paralelo a una conversación → una fila con cuenta 20; leer mientras entra un mensaje → queda sin leer si el mensaje es posterior; dos jobs de correo del mismo aviso → un correo.
- **Aislamiento de tenant** (`tests/isolation`): declarar las operaciones nuevas (listar, contar, leer, preferencias, suscripciones), las tablas nuevas y los jobs; una persona de la empresa B no ve ni marca avisos de A; una suscripción de A no recibe pushes de B; `notification.changed` no cruza empresas ni personas.
- **E2E**: Ana asigna una conversación a Bruno; Bruno ve la campana con 1, abre el centro, entra a la conversación y la campana vuelve a 0; Bruno apaga «mensaje nuevo» en el panel y un mensaje del cliente no suma.

## 12. Criterios de aceptación

- [ ] Dado que Ana asigna a Bruno una conversación, cuando Bruno tiene el panel abierto, entonces su campana muestra 1 sin recargar y Ana no recibe nada.
- [ ] Dado que la asignación automática da una conversación a Bruno, entonces Bruno recibe «Te asignaron esta conversación».
- [ ] Dado que Bruno toma una conversación, entonces nadie recibe un aviso.
- [ ] Dado que el cliente manda 3 mensajes en una conversación de Bruno, entonces Bruno tiene un solo aviso de esa conversación con «3 mensajes nuevos».
- [ ] Dado un aviso «asignada» sin leer, cuando llega un mensaje, entonces sigue diciendo «asignada» y la cuenta sube.
- [ ] Dado que Bruno abre la conversación, entonces su aviso queda leído en todos sus dispositivos.
- [ ] Dado que Bruno tiene el correo activo para «asignada» y lee la conversación antes de 5 minutos, entonces no recibe correo; si no la lee, recibe uno solo aunque lleguen más mensajes.
- [ ] Dado que Bruno no tiene el correo verificado, entonces nunca recibe correos de avisos.
- [ ] Dado que Bruno activó el push y tiene el panel en segundo plano, cuando le asignan una conversación, entonces el sistema operativo muestra un aviso sin el texto del mensaje, y al pulsarlo se abre la conversación.
- [ ] Dado que el servicio push responde 410, entonces la suscripción se borra.
- [ ] Dado un endpoint push que no es de un servicio conocido, entonces la API responde 422 `invalid_push_endpoint`.
- [ ] Dado que Bruno sale de la bandeja, entonces los avisos de esa bandeja dejan de listarse y no le llegan correos ni pushes de ellos.
- [ ] Dado el mismo fan-out repetido, entonces la cuenta no cambia.
- [ ] Dado un aviso de hace 31 días, después del barrido diario ya no existe.
- [ ] (P2) Dado que Ana menciona a Carla en una nota, entonces Carla recibe «Ana te mencionó» aunque la conversación no sea suya.
- [ ] Ninguna tabla, log ni push guarda texto de mensajes.

## 13. Rollout

- Migración con las tablas nuevas (y `messages.mention_ids` si P2). Sin datos que migrar: sin filas valen las preferencias por defecto.
- VAPID opcional: sin claves no hay push y lo demás funciona. `omni config secrets` genera las claves; `upgrade.sh` rellena las que falten en el `.env` de producción (como `S3_SECRET_KEY` en 0029).
- Nueva cola River `notifications` con concurrencia acotada, para que un atasco de correos no frene la ingesta.
- El service worker se sirve desde la raíz del panel (`/sw.js`) para poder recibir pushes de todas las rutas. Caddy y el compose de producción lo sirven sin caché larga.
- Guía local: `docs/guides/notifications/README.md` con los pasos para probar campana, correo (Mailpit), push e instalación en `localhost`.
- El manifiesto y los iconos se sirven desde la raíz del panel; la imagen web y Caddy no cachean `sw.js` ni el manifiesto.

## 14. Clarificaciones

- 2026-12-19 · Diego aprobó las 8 recomendaciones de §15 tal como están («Ok perfecto apruebo todo»):
  - P1 → avisos de asignada, mensaje nuevo y conversación nueva (apagada por defecto); notas solo con mención.
  - P2 → menciones `@` en notas en esta spec, solo personas, hasta 10 por nota.
  - P3 → un aviso por persona y conversación con la cuenta.
  - P4 → correo por defecto para asignada y mención, con 5 minutos de espera y uno por periodo sin leer.
  - P5 → push del navegador con VAPID, sin el texto del mensaje. Librería pequeña con ADR.
  - P6 → sonido una vez por aviso con la pestaña oculta; contador en el título.
  - P7 → 30 días y 300 avisos por persona y empresa.
  - P8 → sin posponer avisos; sí «marcar como no leída».
- 2026-12-19 · Diego pidió además instalar el panel como app (PWA) y un ícono del canal en la lista de conversaciones. Se suman a esta spec (§9.1, §9.2) porque la PWA comparte el service worker del push y el ícono es un cambio pequeño de la misma lista.

## 15. Preguntas abiertas

Respondidas el 2026-12-19 (§14). Se dejan para referencia.

> PREGUNTA P1: ¿Qué avisos incluimos? **Recomiendo:** asignada a mí, mensaje nuevo en mis conversaciones (del cliente o de otra persona que responde) y conversación nueva sin asignar en mis bandejas (apagada por defecto, como Chatwoot). Las notas avisan solo con mención (P2). SLA y reglas automáticas, con sus specs.

> PREGUNTA P2: ¿Hacemos las menciones `@` en notas en esta spec? **Recomiendo sí:** Chatwoot las tiene, las notas ya existen y son la forma de pedir ayuda a un compañero dentro de la conversación. Solo personas (no equipos), hasta 10 por nota, con la lista de quienes tienen acceso.

> PREGUNTA P3: ¿Un aviso por conversación que se actualiza, o un aviso por cada evento? **Recomiendo uno por conversación** con la cuenta («3 mensajes nuevos»): es lo que Chatwoot acaba mostrando (borra los anteriores), pero sin duplicados ni borrados, y la lista no se llena con una conversación activa.

> PREGUNTA P4: ¿Cómo mandamos el correo? **Recomiendo:** por defecto solo para «asignada» y «mención»; esperar 5 minutos (configurable) y no mandarlo si ya lo leíste; uno por conversación hasta que la leas. Chatwoot lo manda al instante y uno por aviso.

> PREGUNTA P5: ¿Incluimos el push del navegador ahora, y con qué contenido? **Recomiendo incluirlo** con claves VAPID (las genera `omni config secrets`) y una librería pequeña de Web Push con su ADR (o el cifrado RFC 8291 propio con la librería estándar de Go, si prefieres cero dependencias). El aviso lleva el motivo, el número de conversación y el nombre del contacto, **sin el texto del mensaje**, porque se ve en la pantalla bloqueada y pasa por los servidores de Google, Mozilla o Apple.

> PREGUNTA P6: ¿Sonido y contador en la pestaña? **Recomiendo:** sonido corto por aviso nuevo, solo con la pestaña oculta (opción «siempre»), para «mis conversaciones» por defecto, sin repetir cada 30 segundos como Chatwoot. El título de la pestaña muestra el número sin leer. Un solo tono (sin elegir entre varios) para empezar.

> PREGUNTA P7: ¿Cuánto guardamos? **Recomiendo** lo de Chatwoot: 30 días y 300 avisos por persona y empresa, con un barrido diario. Los avisos de conversaciones a las que perdiste acceso se ocultan y se borran con el barrido.

> PREGUNTA P8: ¿Posponer avisos como Chatwoot? **Recomiendo no:** ya se puede posponer la conversación, que es lo que importa, y dos formas de posponer confunden. Sí «Marcar como no leída».

## 16. Notas de implementación (2026-12-19)
- **Un aviso por evento, aunque lleguen en paralelo.** Los trabajos de reparto de un mismo mensaje pueden correr a la vez y en desorden. Cada evento se reclama una vez por persona en `notification_events` (`ON CONFLICT DO NOTHING`), y `notifications.read_seq` ignora los mensajes que la persona ya leyó. El autor y el último evento solo cambian si el evento es igual o más nuevo que el guardado. El test `TestNotifications_ConcurrentEventsOneNotice` lo cubre.
- **La campana se carga aparte.** La carga inicial estaba en 249,5 KB y la campana con su contador no cabía. Va diferida (`React.lazy`) en el pie de la barra lateral, junto al menú del perfil, y el adaptador de contactos también pasó a carga diferida. Carga inicial: 249,9 KB.
- **Preferencias en Ajustes → Avisos** (`/settings/notifications`), al lado de los demás ajustes del panel, en lugar de una página dentro del perfil.
- **Push sin dependencias.** RFC 8291 (`aes128gcm`) y VAPID (ES256) con la biblioteca estándar de Go ([ADR-0045](../../docs/adr/0045-web-push-standard-library.md)), probado con el vector del apéndice A del RFC. Solo se aceptan endpoints de los servicios push conocidos (Google, Mozilla, Microsoft, Apple); `PUSH_ALLOW_ANY_ENDPOINT=true` lo abre para pruebas y se rechaza en producción. La suscripción se guarda cifrada con el keyring de credenciales.
- **Producción.** `init-env.sh` y `upgrade.sh` ya generan con `omni config secrets` los secretos que faltan, VAPID incluido. Caddy sirve `sw.js` y el manifiesto con `no-cache`, como el resto fuera de `/assets/`. Cada build pone su versión en `sw.js` (huella del manifiesto de Vite).
- **Métricas.** `omni.notifications.changed`, `omni.notifications.email`, `omni.notifications.push` y `omni.notifications.swept`.
- **E2E.** En `e2e/whatsapp.spec.ts`, porque necesita conversaciones en el número del Meta falso: el admin asigna a un agente, la campana del agente pasa a 1, el agente entra desde el centro y vuelve a 0, apaga «Mensaje nuevo» en el panel y el siguiente mensaje no suma. Correo diferido, push y aislamiento están en `internal/bootstrap/notifications_integration_test.go` y `tests/isolation`.
- **Guía de prueba local:** [docs/guides/notifications/README.md](../../docs/guides/notifications/README.md).
