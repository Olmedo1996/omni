# 0028 · Widget web de chat en vivo

**Estado:** Approved (Diego, 2026-12-17) · **Módulo dueño:** channels (proveedor `webchat`) con integrations (conexión, secretos) y una app nueva `web/apps/widget` · **Depende de:** 0012, 0013, 0017, 0023, 0027 · **Fecha:** 2026-12-17

> Backlog: línea 0021 `channel-webchat` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs) (Ch10, W1–W7, D4). Lleva el número 0028 porque 0021 a 0027 ya están usados.
> Referencias: [chatwoot-web-widget](../../docs/research/chatwoot-web-widget.md) (comportamiento de Chatwoot v4.20.3), [chatwoot-features](../../docs/research/chatwoot-features.md) §2.6.1, [chatwoot-issues](../../docs/research/chatwoot-issues.md) #11804 y #11162, [03](../../docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md) (widget en otro origen, `postMessage` estricto, HMAC), [04](../../docs/plan/04_ESTRUCTURA_REPO_MODULAR.md) (`web/apps/widget`), [ADR-0027](../../docs/adr/0027-license.md) (widget MIT), [ADR-0028](../../docs/adr/0028-initial-channels.md), [JOURNEYS](../../docs/JOURNEYS.md) D4. Solo comportamiento; no se copia código.

## 1. Problema
Hoy una empresa solo recibe conversaciones por WhatsApp y Telegram. Muchas quieren atender a quien visita su web sin pedirle que instale nada. Es el canal que más usan los equipos pequeños de Chatwoot.

Chatwoot lo resuelve, con fallos que no queremos repetir ([análisis](../../docs/research/chatwoot-web-widget.md) §10):
- los dominios permitidos solo frenan el iframe: la API acepta mensajes desde cualquier sitio con el token público;
- `postMessage` con destino `'*'` y sin comprobar el origen;
- el secreto HMAC se guarda en claro y el token del visitante es un JWT de 180 días que no se puede revocar;
- la conversación y el primer mensaje se crean por dos caminos, uno sin transacción (#11804);
- la lista de disponibilidad expone el estado de cada miembro del inbox sin autenticar.

## 2. Objetivos / No objetivos
**Objetivos**
- Un inbox de tipo widget: el admin lo crea, copia un `<script>` y lo pega en su web (D4).
- W1 apariencia: color, título y subtítulo de bienvenida, tiempo de respuesta, posición, idioma.
- W2 formulario previo: nombre, email y teléfono, cada uno activable y obligatorio, más un texto; validado también en el servidor.
- W3 identidad con HMAC, opcional u obligatoria.
- W4 dominios permitidos, comprobados en el iframe y en la API.
- W5 SDK pequeño y versionado: abrir, cerrar, identificar, idioma, reiniciar y eventos.
- W6 emojis y «Finalizar conversación». Los adjuntos dependen de la pregunta 1.
- W7 disponibilidad: «en línea» o «respondemos en …», con nombre y avatar de quien puede atender.
- Mensajes en tiempo real en los dos sentidos, "escribiendo" en los dos sentidos y «visto».
- Pedir el email al visitante anónimo después de su primer mensaje.

**No objetivos** (después del MVP o en otra spec)
- Etiquetas y atributos personalizados desde el SDK (W8, W9), y campos personalizados en el formulario previo: llegan con atributos personalizados (backlog `organize-conversations`).
- Transcripción por email (W10), campañas, artículos de ayuda, videollamada (W12).
- Saludo automático y mensaje fuera de horario (pregunta 6).
- SDK para apps móviles nativas.

## 3. Actores, tenant y permisos
- **Admin**: crea y configura el widget, ve y rota el secreto HMAC. Supervisores y agentes no ven el secreto.
- **Agente**: atiende las conversaciones del widget como las de cualquier otro inbox (dueño, reglas de respuesta, asignación automática de 0027).
- **Visitante**: anónimo hasta que deja su email o el sitio lo identifica. No tiene cuenta.
- **Sitio del cliente**: incrusta el widget y, si quiere, firma la identidad en su servidor.

Tenant: la petición pública no tiene sesión. El tenant sale de la **clave pública validada** del widget (lleva el tenant y un token opaco, como la URL de webhook de 0017) y del token del visitante, nunca del cuerpo. Todo lo demás corre con `tx.WithTenant`.

## 4. Flujos
### Principal: instalar (D4)
1. El admin crea un inbox «Chat web»: nombre, URL del sitio, color. Puede ajustar dominios permitidos, formulario previo, HMAC y marcas en las pestañas del inbox.
2. La pestaña «Instalación» muestra el `<script>` listo para copiar, el secreto HMAC (oculto, con «Mostrar» y «Rotar») y un ejemplo de firma en el servidor.
3. El admin lo pega antes de `</body>`. Al cargar, aparece la burbuja.

### Principal: conversar
1. El visitante abre la burbuja. Ve título, subtítulo, «En línea» o «Solemos responder en unos minutos», y los avatares de quien atiende.
2. Si el formulario previo está activo, lo completa. Si no, escribe directamente.
3. Con el primer mensaje se crean, en **una transacción**, el contacto (si no existía), su identidad en la conexión, la conversación y el mensaje. Se encola la asignación automática (0027).
4. Si no dejó email, el widget le muestra una tarjeta «Déjanos tu email para avisarte» una sola vez por conversación.
5. El agente responde desde la bandeja. El visitante lo ve al instante y ve "escribiendo" mientras el agente redacta; el agente ve "escribiendo" mientras el visitante redacta, sin ver el texto.
6. Al abrir el widget, los mensajes del agente quedan como **leídos** y el agente lo ve.
7. Si la marca está activa, el visitante puede «Finalizar conversación»: queda resuelta.

### Principal: identificar (W3, W5)
1. El sitio llama `Omni.setUser({ identifier, name, email, identifierHash })` con el hash calculado en su servidor.
2. Con hash válido, el visitante queda vinculado al contacto que tenga esa identidad verificada en esta conexión, y ve su conversación desde cualquier navegador.
3. `Omni.reset()` al cerrar sesión: revoca el token del visitante y empieza uno anónimo nuevo.

### Alternativos y de fallo
- Página fuera de los dominios permitidos: el navegador no muestra el iframe (`frame-ancestors`) y la API responde `403 origin_not_allowed`.
- HMAC obligatorio sin hash o con hash inválido: `401 identity_required`; el widget muestra «No pudimos verificar tu sesión».
- Conversación resuelta: si el visitante escribe dentro de la ventana de reapertura del inbox se reabre; si no, se crea otra (regla de 0011).
- Contacto bloqueado: el mensaje se guarda como ignorado (regla de 0007) y el widget no muestra ningún error al visitante.
- Inbox archivado o conexión desconectada: el `<script>` no muestra la burbuja.
- Sin conexión: el widget reintenta con el mismo `client_message_id` y marca «No enviado, reintentar».
- Crawler (user agent de bot): `204` sin crear visitante.
- Demasiadas peticiones: `429` con `Retry-After`.

## 5. Reglas de negocio e invariantes
- Un widget es una `ChannelConnection` con `provider = 'webchat'` y un inbox, como los demás canales. Su clave pública no es un secreto; el secreto HMAC sí, y se cifra como cualquier credencial (`credcrypt`, re-cifrado de 0023).
- El visitante es una identidad de contacto en la conexión: anónima (`v:<id del visitante>`) o verificada (`u:<identifier>`). Nunca se une por nombre o email sin verificar ([DOMAIN_MODEL](../../docs/DOMAIN_MODEL.md) §4).
- El email que deja el visitante se guarda en el contacto, pero **no** lo une a otro contacto con el mismo email.
- Una conversación activa por (inbox, contacto), como en todos los canales.
- Las notas internas nunca llegan al visitante, ni por la API ni por tiempo real.
- El visitante solo lee su propia conversación más reciente del inbox. Con identidad verificada, la más reciente del contacto en ese inbox.
- Dominios permitidos: lista de hosts, con comodín solo al inicio (`*.ejemplo.com`). Vacía significa cualquiera, y la pantalla lo avisa.
- Disponibilidad: «en línea» si algún miembro del inbox está conectado y acepta conversaciones (presencia de 0027). Se devuelven nombre y avatar de hasta 5 de ellos, nunca el estado de cada uno ni quién está ocupado.
- Texto del visitante: hasta 4 000 caracteres por mensaje.

## 6. Concurrencia e idempotencia
- **Primer mensaje**: find-or-create de contacto, identidad y conversación con `ON CONFLICT` en la misma transacción que el mensaje (#11804). Dos pestañas que escriben a la vez terminan en una conversación.
- **Reintentos**: cada mensaje lleva `client_message_id` (UUID del widget); único por (conversación, `client_message_id`). El reintento devuelve el mismo mensaje.
- **Identificar**: la vinculación de un visitante anónimo a un contacto verificado bloquea la fila del visitante con `FOR UPDATE`; dos `setUser` simultáneos dejan un solo resultado.
- **Leído**: `last_seen_seq` del visitante solo sube (`GREATEST`).
- **Finalizar**: `UPDATE` condicional con `version`; si un agente la reabre a la vez, gana el último cambio válido y ambos lo ven.
- "Escribiendo" no se guarda: viaja por el bus de tiempo real y caduca a los 6 s sin renovar.
- Mensaje mientras se resuelve: gana el mensaje (regla de 0011).

## 7. Contratos
### API pública del widget (`/widget/v1`, en el origen del widget)
Autenticación: cabecera `X-Omni-Widget` (clave pública) y `Authorization: Bearer <token del visitante>`; se comprueba `Origin` contra los dominios permitidos.

| Método y ruta | Qué hace |
|---|---|
| `POST /session` | Devuelve la configuración pública y un token de visitante (nuevo, o renovado si se envía el anterior) |
| `GET /conversation` | La conversación actual y sus mensajes (paginado por `seq`) |
| `POST /messages` | Envía un mensaje; crea la conversación si hace falta |
| `PATCH /contact` | Nombre, email y teléfono del formulario previo o de la tarjeta de email |
| `POST /identify` | Identidad verificada con HMAC |
| `POST /seen` | Marca leído hasta un `seq` |
| `POST /typing` | Empieza o termina "escribiendo" |
| `POST /conversation/resolve` | Finalizar conversación (si la marca está activa) |
| `POST /session/revoke` | `reset()` |
| `GET /ws` | WebSocket del visitante: solo eventos de su conversación |

Errores: `401 identity_required`, `403 origin_not_allowed`, `403 widget_disabled`, `404 conversation_not_found`, `409 conversation_resolved` (si la marca de finalizar impide escribir), `422` con campos, `429`.

### API del panel (`/api/v1`, sesión de agente)
- `POST /inboxes` con `channel = webchat`; `GET/PUT /inboxes/{id}/webchat` (apariencia, formulario previo, dominios, marcas, HMAC obligatorio).
- `GET /inboxes/{id}/webchat/install` (script y secreto, solo admin), `POST /inboxes/{id}/webchat/hmac-secret/rotate` (con gracia de 24 h como la rotación de 0023).

### SDK (`window.Omni`, versión 1)
`Omni.init({ key, locale?, position?, hideBubble? })`, `open()`, `close()`, `toggle()`, `setUser({ identifier, identifierHash, name?, email?, phone? })`, `setLocale(locale)`, `reset()`, `on(event, fn)` con `ready`, `open`, `close`, `unread` y `message`. Las llamadas antes de cargar quedan en cola. Ver pregunta 8.

### Mensajería sitio ↔ iframe
`postMessage` con destino exacto (el origen del widget hacia el iframe, el origen del sitio hacia la página) y comprobación de `event.origin` y `event.source` en los dos lados. Mensajes con `v: 1` y un tipo de una lista cerrada.

### Tiempo real
- Agentes: los eventos de siempre, más `conversation.typing` (sin texto; quién y si empieza o termina) y `message.updated` cuando el visitante lee.
- Visitante: `message.created`, `message.updated`, `conversation.updated` y `conversation.typing` de **su** conversación, con el mismo sobre sin contenido (el widget pide el mensaje).

## 8. Datos
- `channel_connections`: `provider = 'webchat'`; `external_id` = clave pública; `config` (jsonb validado) con URL del sitio, apariencia, formulario previo, dominios y marcas; `credentials_enc` con el secreto HMAC. Rotación del secreto con las columnas de token anterior de 0023.
- `inboxes`: nada nuevo.
- Nueva `widget_visitors`: `id`, `tenant_id`, `connection_id`, `contact_id`, `token_hash` (único), `verified_identifier` (nulo si anónimo), `last_seen_seq` por conversación en `widget_visitor_reads`, `expires_at` (deslizante, 180 días), `revoked_at`, `created_at`, `last_active_at`, `meta` (idioma, navegador, URL de origen; sin IP). FKs compuestas con `tenant_id`, RLS.
- `messages`: se reutiliza el índice único (`conversation_id`, `client_message_id`) que ya existe para los reintentos del composer.
- Retención: visitantes caducados sin conversación se borran a los 30 días (job diario).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Canal | `channel_web_widgets` polimórfico | `channel_connections` + `config` validado | mismo modelo para todos los canales |
| Secreto HMAC | `hmac_token` en claro | cifrado, rotación con gracia | una fuga de la BD no permite suplantar visitantes |
| Visitante | `contact_inboxes` + JWT 180 días | `widget_visitors`, token opaco con hash | revocable y sin datos dentro |
| Dominios | `frame-ancestors` | `frame-ancestors` + `Origin` en la API | la API pública no queda abierta |
| `postMessage` | `'*'`, sin origen | destino y origen exactos | ningún otro marco lee ni inyecta |
| Primer mensaje | dos caminos (#11804) | uno, en transacción, idempotente | sin conversaciones duplicadas |
| Disponibilidad | estado de cada miembro | «en línea» global + hasta 5 nombres y avatares | no expone quién está ocupado |

## 9. UX
- **Widget** (app aparte, `web/apps/widget`, MIT): burbuja; pantalla de inicio con bienvenida, disponibilidad y «Empezar conversación»; formulario previo; conversación con burbujas, hora, «Enviando», «No enviado», "escribiendo", emojis; menú con «Finalizar conversación». Modo claro y oscuro según el sitio o `prefers-color-scheme`. Español e inglés (resto de idiomas después). Accesible con teclado y lector de pantalla; en móvil ocupa la pantalla completa. Presupuesto: cargador ≤ 5 KB gzip, app ≤ 60 KB gzip (pregunta 3).
- **Panel**: tipo «Chat web» en «Nuevo inbox»; pestañas del inbox «Apariencia» (con vista previa en vivo), «Formulario previo», «Seguridad» (dominios, HMAC obligatorio, secreto) e «Instalación». Se cargan bajo demanda para no pasar del presupuesto inicial de 250 KB.
- **Bandeja**: icono de canal web; en el panel del contacto, la URL de origen y el navegador; "escribiendo" del visitante bajo el último mensaje; «Visto» en los mensajes que el visitante leyó; aviso «El visitante no está conectado» cuando no tiene el widget abierto.
- Diseño del panel como en libredesk; comportamiento del widget como Chatwoot con las mejoras de §8.

## 10. Observabilidad y auditoría
- Métricas: `omni.widget.sessions` (nuevas/renovadas), `omni.widget.messages` (por resultado), `omni.widget.rejected` (por motivo: origen, HMAC, límite, bot), `omni.widget.ws.connections`.
- Logs sin contenido, sin token, sin identifier ni hash; el origen rechazado sí se registra.
- Auditoría: crear, cambiar configuración, rotar o mostrar el secreto HMAC, cambiar dominios.
- Diagnóstico (0017/0023): la salud de un widget es «activo» mientras el inbox lo esté; sin comprobaciones periódicas.

## 11. Tests
- **Unitarios**: validación de `config`, dominios con comodín, HMAC (vectores compatibles con la fórmula de Chatwoot), límites, mensajería `postMessage` (origen incorrecto ignorado).
- **Integración**: sesión, primer mensaje, reintento idempotente, formulario previo, tarjeta de email una vez, identificar y vincular, reset, finalizar, leído, notas internas que no llegan, reapertura, bloqueado.
- **Concurrencia**: dos primeros mensajes a la vez → una conversación; dos `setUser` a la vez; finalizar mientras el agente responde.
- **Aislamiento** (`tests/isolation`): la clave de un widget del tenant A no abre nada del tenant B; un token de visitante no lee otra conversación ni el WebSocket de otro visitante; tablas nuevas declaradas.
- **Seguridad**: origen no permitido en API y en `frame-ancestors`; HMAC inválido; token revocado o caducado; límites por IP y por visitante.
- **Web**: Vitest + MSW en widget y panel; presupuesto de bundle del widget en CI.
- **E2E** (CI): el admin crea el widget, una página de prueba lo incrusta, el visitante escribe, el agente responde y el visitante lo ve; HMAC obligatorio.

## 12. Criterios de aceptación
- [ ] Dado un inbox de chat web, cuando el admin copia el script y lo pega en una página permitida, entonces aparece la burbuja con su color y textos.
- [ ] Dado un visitante nuevo, cuando envía su primer mensaje, entonces en la bandeja aparece una conversación con ese mensaje y se asigna según 0027.
- [ ] Dado un reintento del mismo mensaje, entonces no hay mensaje duplicado.
- [ ] Dada una página fuera de los dominios permitidos, entonces el iframe no se muestra y la API responde `403`.
- [ ] Dado HMAC obligatorio, cuando `setUser` llega sin hash válido, entonces `401` y no se vincula nada.
- [ ] Dado un hash válido, cuando el mismo usuario abre el sitio en otro navegador, entonces ve su conversación.
- [ ] Dado que el agente escribe, entonces el visitante ve "escribiendo" y luego la respuesta sin recargar.
- [ ] Dada una nota interna, entonces el visitante nunca la recibe.
- [ ] Dado `reset()`, entonces el token anterior deja de servir.
- [ ] El bundle del widget cumple su presupuesto y el panel sigue por debajo de 250 KB.

## 13. Rollout
- Migración nueva; sin datos que convertir.
- El widget se sirve desde su propio origen (pregunta 2). En local, un segundo puerto del mismo binario; en producción, Caddy añade el host del widget.
- `omni config check` avisa si falta `WIDGET_PUBLIC_URL`.
- Guía `docs/guides/webchat/README.md` con pasos para probar en local con una página de ejemplo.

## 14. Clarificaciones
Diego aprobó las 8 recomendaciones de §15 («Aprobar las 8», 2026-12-17):
- P1 adjuntos → R: spec propia de adjuntos para todos los canales justo después; el widget sale con texto y emojis.
- P2 origen → R: subdominio propio servido por el mismo binario; en local, otro puerto.
- P3 librería → R: Preact con CSS propio, ADR y presupuesto de 60 KB gzip (app) y 5 KB (cargador).
- P4 anónimo → identificado → R: se une solo con HMAC válido; fórmula HMAC-SHA256 hexadecimal, compatible con Chatwoot.
- P5 formulario previo → R: nombre, email y teléfono activables y obligatorios; tarjeta de email activa por defecto; campos personalizados después.
- P6 saludo y horario → R: en la spec de reglas de automatización.
- P7 aviso por email → R: aviso «tienes una respuesta» con enlace, como mucho uno cada 30 min por conversación y solo si el visitante no tiene el widget abierto; contestar por email con el canal de email.
- P8 SDK → R: API propia `window.Omni` versión 1 y tabla de equivalencias con Chatwoot en la guía.

## 15. Preguntas abiertas (decididas, ver §14)
Cada una con mi recomendación.

1. **Adjuntos**. Omni todavía no guarda adjuntos en ningún canal (WhatsApp y Telegram muestran una tarjeta). ¿Los hacemos dentro de esta spec solo para el widget, o en una spec propia de adjuntos para todos los canales justo después?
   *Recomiendo* una spec propia justo después: subida con URL prefirmada al S3 que ya está en el compose, vista previa en la bandeja y media de WhatsApp y Telegram a la vez. El widget sale con texto y emojis, y el botón de adjuntar aparece cuando esa spec se fusione.
2. **Origen del widget**. Necesita un origen distinto del panel para que un fallo en el widget no alcance la sesión de los agentes. ¿Subdominio propio (`chat.tudominio.com`) o una ruta del mismo dominio?
   *Recomiendo* subdominio propio, servido por el mismo binario. Caddy pide el certificado solo; en la instalación solo hay que añadir un registro DNS. En local, otro puerto.
3. **Librería del widget**. React pesa unos 45 KB gzip solo de base; Preact, unos 4 KB con la misma forma de escribir componentes.
   *Recomiendo* Preact con CSS propio, sin Radix ni TanStack, con un ADR y presupuesto de 60 KB gzip para la app y 5 KB para el cargador. El panel sigue en React.
4. **Unir al visitante anónimo con el usuario identificado**. Si alguien escribe sin identificarse y luego inicia sesión en el sitio, ¿su conversación pasa al contacto identificado?
   *Recomiendo* que sí, solo con HMAC válido: el visitante y su conversación pasan al contacto con esa identidad verificada, y queda en la línea de tiempo. Sin HMAC el identificador se guarda como dato no verificado y no une nada. Usamos la misma fórmula que Chatwoot (HMAC-SHA256 en hexadecimal), así el código del sitio sirve igual.
5. **Formulario previo y email**. Omni todavía no tiene atributos personalizados. ¿Alcanza con nombre, email y teléfono (cada uno activable y obligatorio) y la tarjeta para pedir el email?
   *Recomiendo* eso ahora, con la tarjeta de email activa por defecto, y los campos personalizados cuando lleguen los atributos personalizados.
6. **Saludo automático y fuera de horario**. En Chatwoot son ajustes del inbox. En nuestro roadmap están en la spec de reglas de automatización, junto con el horario laboral.
   *Recomiendo* dejarlos allí. El widget muestra ya bienvenida, tiempo de respuesta y «en línea» según la presencia real de 0027.
7. **Avisar por email cuando el visitante se fue**. Chatwoot manda las respuestas por email si tiene el email del visitante. Omni ya envía emails (confirmaciones), pero aún no recibe emails.
   *Recomiendo* ahora un aviso por email «Tienes una respuesta de X» con un enlace a la página donde escribió, una vez por conversación cada 30 min y solo si el visitante no tiene el widget abierto; contestar por email cuando exista el canal de email.
8. **API del SDK**. ¿Copiamos los nombres de Chatwoot (`window.$chatwoot`, `setUser(identifier, user)`) para facilitar la migración, o una API propia?
   *Recomiendo* una API propia pequeña (`window.Omni`, §7) con versión, y en la guía una tabla de equivalencias con Chatwoot. Una capa de compatibilidad nos ataría a sus nombres y errores.

## 16. Notas de implementación (2026-12-17)
- **Origen propio en producción.** La imagen `omni` incluye el widget compilado en `/widget` (`WIDGET_ASSETS_DIR`). El compose fija `WIDGET_PUBLIC_URL=https://${WIDGET_DOMAIN}` (por defecto `widget.<DOMAIN>`) y Caddy sirve ese host aparte: solo `/widget/*` hacia la API, sin la cabecera `frame-ancestors 'none'` del dashboard (la API pone en `/widget/frame` la lista de cada widget) y `404` para todo lo demás. En local, `make dev` levanta el servidor de Vite del widget en `:5174`, con `/widget/v1` hacia la API.
- **Sesión.** El token del visitante se guarda en el `localStorage` del sitio (lo maneja `sdk.js`), y `POST /session` es la única llamada entre orígenes; el resto lo hace el iframe desde el origen del widget.
- **WebSocket.** Se abre cuando el visitante ya tiene contacto, es decir, después de su primer mensaje o del formulario previo; antes no hay conversación que escuchar.
- **Crear el inbox.** El asistente solo pide la URL del sitio. La clave pública y el secreto HMAC son campos que genera el proveedor (`Field.Generated`, `ProviderField.generated` en OpenAPI) y no aparecen en el formulario.
- **"Escribiendo" y conexión en la bandeja.** Una capacidad nueva del canal, `Capabilities.Typing` (`channel.features.typing` en la API), decide si el composer avisa de que el agente escribe; nunca las notas internas. El detalle de la conversación trae `visitor` (conectado, página y navegador) del último visitante del contacto, y se vuelve a pedir cada 60 s mientras exista.
- **«Visto».** Es el estado de entrega «Leído» que ya tenían los mensajes; no hay marca nueva.
- **Métricas.** `omni.widget.sessions`, `omni.widget.messages`, `omni.widget.rejected` y `omni.widget.ws.connections` (sockets de visitantes abiertos, sin etiquetas).
- **E2E.** `e2e/webchat.spec.ts`: el admin crea el inbox, activa el formulario previo, copia el código, una página servida por el propio test en otro origen lo incrusta, el visitante escribe, el agente ve la página y "escribiendo" y responde, y el visitante lo ve. HMAC obligatorio, reset y finalizar están en los tests de integración (`internal/bootstrap/webchat_integration_test.go`), y el aislamiento en `tests/isolation`.
- **Guía de prueba local:** [docs/guides/webchat/README.md](../../docs/guides/webchat/README.md).
