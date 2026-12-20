# 0035 · Canal de correo (IMAP/SMTP)

**Estado:** Approved · **Módulo dueño:** `channels` (paquete `email` nuevo) · **Fecha:** 2026-12-20

## 1. Problema

El MVP promete atender por **WhatsApp, Telegram, widget y email** desde una bandeja única (spec 0000), y el correo es el único de los cuatro que falta. Muchos clientes escriben a `soporte@empresa.com` y hoy ese buzón queda fuera de omni: no tiene asignación, SLA, reglas, informes ni búsqueda.

En Chatwoot el correo funciona, pero relee los últimos dos días en cada pasada, depende de Redis para no duplicar, guarda las contraseñas en claro si falta la clave de cifrado, muestra el HTML del correo dentro de la página del agente y abre una conversación nueva por cada correo que no responde a otro (`docs/research/chatwoot-email.md` §7).

## 2. Objetivos / No objetivos

**Objetivos**
- Conectar un buzón propio por **IMAP** (leer) y **SMTP** (enviar) con usuario y contraseña (o contraseña de aplicación), como una bandeja más.
- Leer el correo nuevo cada minuto, sin perder ni duplicar mensajes, sin marcarlo como leído ni moverlo en el buzón.
- Unir cada correo a su conversación por las cabeceras del hilo (`In-Reply-To`, `References`) y a su contacto por la dirección.
- Mostrar el correo de forma segura: HTML saneado en el servidor y dentro de un **iframe aislado**, imágenes remotas bloqueadas hasta que el agente las pida, parte citada plegada.
- Responder por SMTP con asunto, `Message-ID`, `In-Reply-To` y `References` correctos, para que el cliente vea un solo hilo en su programa de correo; con **CC y CCO**, adjuntos y la opción de citar el correo anterior.
- Que todo lo que ya existe (asignación, reglas, SLA, avisos, informes, búsqueda, acciones masivas, adjuntos por bandeja, salud de la conexión) funcione igual con el correo.

**No objetivos** (ver §15 para lo que se pregunta)
- Dirección de reenvío propia de omni (`reply+…@dominio`): necesita infraestructura de correo entrante (spec 0000, Ch13, Después).
- OAuth de Microsoft (spec 0000, Después).
- Varias carpetas (solo `INBOX`), etiquetas de Gmail, borrar o mover correos en el buzón.
- Reenviar un correo a un tercero desde omni, transcripción por correo, continuidad del widget por correo (Después).
- Firma por agente y plantillas de correo con marca (Después).

## 3. Actores, tenant y permisos

| Acción | admin | supervisor | agente |
|---|---|---|---|
| Crear, configurar, desconectar y archivar una bandeja de correo | sí | no | no |
| Ver la salud de la conexión | sí | sí | no |
| Leer y responder correos de una bandeja | miembro | miembro | miembro |
| Cargar imágenes remotas de un correo | quien ve la conversación | ídem | ídem |

Sin permisos nuevos: valen los de bandejas y conversaciones. Todo dato lleva `tenant_id`; el tenant sale de la sesión o, en los jobs, de la conexión.

## 4. Flujos

### Principal: conectar
1. El admin elige **Correo** al crear una bandeja y escribe: dirección del buzón, nombre visible, servidor y puerto IMAP con su seguridad (TLS o STARTTLS), servidor y puerto SMTP con su seguridad, usuario y contraseña (uno para los dos, con la opción de usar otros para SMTP).
2. omni prueba el **login IMAP** (abre `INBOX`) y el **login SMTP** (sin enviar nada), fuera de cualquier transacción. Si falla, dice cuál de los dos y por qué en palabras claras (servidor inalcanzable, contraseña rechazada, certificado inválido).
3. Guarda la conexión con la contraseña cifrada y anota el punto de partida: el `UIDVALIDITY` y el siguiente `UID` del buzón. Desde ahí lee solo correo nuevo (§15 P3).

### Principal: recibir
1. Cada minuto el job `email.poll` toma los buzones activos que toca leer (`FOR UPDATE SKIP LOCKED` sobre su fila de estado) y, sin transacción abierta, pide a IMAP los `UID` mayores que el último leído, hasta 100 por pasada.
2. Por cada correo baja el original con `BODY.PEEK[]` (no lo marca como leído) y, en **una transacción**, guarda un recibo único por (conexión, `UIDVALIDITY`, `UID`) con el original en el almacenamiento de adjuntos y encola su procesamiento con `InsertTx`; avanza el cursor en la misma transacción.
3. El job de procesamiento (el mismo camino que los webhooks, spec 0010) lee el original, lo descarta si es un correo propio de omni o un duplicado por `Message-ID`, busca o crea el contacto por la dirección (§15 P5), encuentra la conversación (§15 P4), guarda el mensaje con su asunto, cabeceras del hilo, texto, HTML saneado, CC y adjuntos (con los tipos permitidos por la bandeja, spec 0029), y marca si es respuesta automática o rebote (§15 P8).
4. A partir de ahí todo sigue como en cualquier canal: realtime, avisos, asignación, reglas, SLA.

### Principal: responder
1. El agente escribe en la caja de respuesta; para una bandeja de correo ve **Para** (el contacto), **CC** y **CCO** (precargados con el CC del último correo del cliente), el **asunto** («Re: …» del correo que responde) y la casilla **«Citar el correo anterior»** (§15 P7).
2. Al enviar, el mensaje se guarda y se encola su entrega como en cualquier canal. La entrega arma el correo (texto y HTML), pone `Message-ID` propio, `In-Reply-To` con el `Message-ID` del correo del cliente que responde y `References` con el hilo, y lo envía por el SMTP del buzón.
3. El `Message-ID` enviado queda guardado como id del proveedor, así la respuesta del cliente vuelve a la misma conversación.

### Alternativos y de fallo
- **Contraseña cambiada o servidor caído:** la lectura falla, la salud de la conexión (spec 0023) pasa a degradada o caída y se avisa una vez por cambio. Tras rechazos de login seguidos se deja de intentar hasta que el admin vuelve a guardar la contraseña («reconectar»), para no bloquear la cuenta en el servidor.
- **`UIDVALIDITY` cambió** (el servidor rehízo el buzón): se toma el nuevo punto de partida desde la fecha del último correo leído, y la deduplicación por `Message-ID` evita repetir los que ya estaban.
- **Correo enorme o mal formado:** sobre el límite de la bandeja (spec 0029) los adjuntos que no caben se anotan sin bajar; un original que no se puede leer queda como recibo fallido en el diagnóstico (spec 0017) con su motivo y se puede reintentar; nunca bloquea los siguientes.
- **SMTP rechaza el envío:** un error definitivo (dirección inválida, mensaje rechazado) marca el mensaje como fallido con el motivo; uno temporal se reintenta como en los demás canales.
- **Contacto sin dirección** (conversación de otro canal): la caja de correo no está disponible; una conversación de correo solo nace de un correo recibido o de una conversación que un agente inicia desde el contacto con su dirección.

## 5. Reglas de negocio e invariantes

- Una bandeja de correo tiene **un** buzón; la misma dirección no puede estar conectada dos veces en la misma empresa (unique).
- Un correo del buzón (conexión, `UIDVALIDITY`, `UID`) se guarda **una sola vez**; un `Message-ID` se guarda una sola vez por bandeja.
- omni **nunca** marca como leído, mueve ni borra correo en el buzón.
- El HTML se sanea **en el servidor** antes de guardarse (sin scripts, formularios, `iframe`, `object`, estilos que salgan de la caja ni manejadores de eventos) y además se muestra dentro de un iframe con `sandbox` sin `allow-scripts` ni `allow-same-origin`. Las imágenes remotas se reemplazan por un marcador hasta que el agente pulsa «Cargar imágenes»; las incrustadas (`cid:`) se sirven como adjuntos.
- Servidores IMAP y SMTP en direcciones privadas o locales se rechazan, salvo `EMAIL_ALLOW_PRIVATE_NETWORK=true` (desarrollo y pruebas), igual que en SSO.
- La contraseña nunca vuelve por la API ni aparece en logs; el original de un correo tampoco se registra en logs.
- El texto que se muestra en la lista y en las notificaciones es el **texto nuevo** del correo, sin la parte citada.

## 6. Concurrencia e idempotencia

- **Dos lecturas del mismo buzón:** la fila de estado del buzón se toma con `FOR UPDATE SKIP LOCKED`; la otra pasada la salta. No hay cerrojos en Redis ni mutex.
- **Lectura repetida tras un fallo:** el recibo es único por (conexión, `UIDVALIDITY`, `UID`) con `ON CONFLICT DO NOTHING`, y el cursor avanza en la misma transacción que los recibos.
- **El mismo correo en dos `UID`** (copias, `UIDVALIDITY` nuevo): el mensaje es único por (bandeja, `Message-ID`); el segundo se cuenta como duplicado.
- **Respuesta del cliente que llega mientras el agente escribe:** igual que hoy, el envío se rechaza si hay mensajes nuevos que el agente no vio.
- **Entrega repetida:** el `Message-ID` saliente se genera al guardar el mensaje (no al enviar), así un reintento manda el mismo id y el cliente no ve dos correos distintos si el primero llegó.

## 7. Contratos

- **Proveedor `email`** en `integrations`: campos de configuración (dirección, nombre, servidores, puertos, seguridad, usuarios) y secretos (contraseñas); `Verify` prueba IMAP y SMTP; salud con la misma prueba (spec 0023).
- **API de mensajes** (`sendConversationMessage`): campos opcionales `email.cc`, `email.bcc`, `email.subject`, `email.quote_previous`; solo válidos en bandejas de correo (422 si no).
- **Mensaje** (`Message`): bloque opcional `email` con asunto, de, para, CC, fecha, si es respuesta automática y si tiene HTML. El HTML se pide aparte en `GET /conversations/{id}/messages/{messageId}/email-html` (saneado, con `Content-Security-Policy` estricta), para no cargar listas pesadas.
- Sin eventos realtime nuevos: el mensaje llega por el evento de siempre.
- Errores nuevos: `email_imap_login_failed`, `email_smtp_login_failed`, `email_server_unreachable`, `email_private_network`, `email_address_taken`, `email_fields_not_allowed`.

## 8. Datos

- `email_mailboxes`: una fila por conexión de correo con el estado de lectura (`uidvalidity`, `next_uid`, `last_polled_at`, `consecutive_login_failures`, `next_poll_at`), `tenant_id`, RLS.
- Recibos: se reutiliza la tabla de recibos de canales (spec 0010) con la clave única del correo; el original va al almacenamiento S3 (spec 0029) con la misma retención que los recibos.
- `messages`: columnas para el `Message-ID` del correo, `In-Reply-To`, `References`, asunto y metadatos de correo (JSONB acotado: de, para, CC, CCO, respuesta automática, rebote), y referencia al HTML saneado guardado aparte. Índice único (bandeja, `Message-ID`) parcial.
- `contacts`: sin cambios (la dirección ya es única por empresa).
- Migración aditiva; ADR nueva para las dependencias (librería IMAP y saneador de HTML).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Lectura | `SINCE ayer` cada minuto, 500 por pasada (`base_fetch_email_service.rb:4,159`) | Cursor `UIDVALIDITY` + `UID`, 100 por pasada | No relee; no pierde correos sin `Message-ID` |
| No duplicar | Cerrojo en Redis + cerrojo consultivo (`fetch_imap_emails_job.rb:41`, `imap_mailbox.rb:52`) | Unique en recibos y mensajes, `SKIP LOCKED` | Corrección en PostgreSQL (CLAUDE.md) |
| Fallos | Contador en caché, 3 intentos (`fetch_imap_emails_job.rb:83-89`) | Recibo fallido visible y reintentable (spec 0017) | No se pierde al reiniciar y se ve |
| Contraseñas | Cifradas si hay clave (`channel/email.rb:44-48`) | Siempre cifradas | Seguridad por defecto |
| Mostrar HTML | Saneado en la página (`Email/Index.vue:154-175`) | Saneado en servidor + iframe aislado + imágenes remotas bloqueadas | Defensa en profundidad y sin píxeles de rastreo |
| Hilo | Conversación nueva por correo sin cabeceras (`conversation_finder.rb:2-7`) | Según §15 P4 | Regla de una conversación activa (ADR-0029) |

## 9. UX

- **Crear bandeja:** tarjeta «Correo» en el asistente; formulario en dos bloques (Recibir · IMAP, Enviar · SMTP) con valores sugeridos para Gmail, Outlook.com y Yahoo (servidor y puerto) y una ayuda sobre contraseñas de aplicación. Botón **Probar conexión** antes de guardar.
- **Pestaña Conexión:** estado de lectura (último correo leído, próxima lectura), salud y **Reconectar** con contraseña nueva.
- **Conversación:** cada correo se ve como una tarjeta con asunto, de, para, CC y fecha; el cuerpo en el iframe con alto ajustado; enlaces «Mostrar texto citado» y «Cargar imágenes»; adjuntos debajo como en los demás canales. Sin HTML, el texto con saltos de línea.
- **Caja de respuesta** en bandejas de correo: Para (solo lectura), CC y CCO editables con chips, asunto editable, casilla «Citar el correo anterior», formato básico (negrita, cursiva, enlaces, listas).
- **Lista:** el asunto aparece antes del texto en la vista previa; icono de correo de la bandeja (spec 0030).
- Estados de carga, vacío y error como en el resto; el iframe tiene un título accesible y el texto plano sigue disponible para lectores de pantalla.
- La bandeja de correo y su caja de respuesta cargan en diferido para no pasar el presupuesto de 250 KB.

## 10. Observabilidad y auditoría

- Métricas: `omni_email_polls_total{result}`, `omni_email_messages_fetched_total`, `omni_email_poll_duration_seconds`, `omni_email_send_total{result}`; las de recibos y entregas existentes llevan `provider="email"`.
- Logs sin contenido, asunto, direcciones ni contraseñas: solo ids de empresa, conexión, recibo y códigos de error.
- Auditoría: crear, reconectar y desconectar la bandeja (ya existe en `integrations`).

## 11. Tests

- **Unitarios:** parseo MIME (texto, HTML, multiparte, codificaciones, `cid:`, adjuntos), recorte de la parte citada, saneador de HTML (lista de ataques conocidos), detección de respuesta automática y rebote, armado de cabeceras de respuesta.
- **Integración** contra un **servidor IMAP/SMTP falso en memoria** (`make email-fake`, también para la prueba local): conectar, recibir, hilo, responder con CC, reconectar, `UIDVALIDITY` cambiado, correo propio ignorado.
- **Concurrencia:** dos lecturas del mismo buzón a la vez → cada correo una vez; el mismo correo en dos `UID` → un mensaje.
- **Aislamiento de tenant:** tabla `email_mailboxes`, job `email.poll`, endpoint del HTML; la misma dirección en dos empresas no se cruza.
- **E2E:** el admin conecta un buzón del servidor falso, llega un correo, el agente lo ve con su asunto, responde con CC y el servidor falso recibe la respuesta con el hilo correcto.

## 12. Criterios de aceptación

- [ ] Dado un buzón conectado, cuando llega un correo nuevo, entonces aparece en omni en menos de 2 minutos, una sola vez, y sigue sin leer en el buzón.
- [ ] Dado que el cliente responde al correo de omni, entonces el mensaje entra en la misma conversación.
- [ ] Dado un correo con script, formulario o imagen remota, cuando el agente lo abre, entonces no se ejecuta nada y la imagen no se pide hasta pulsar «Cargar imágenes».
- [ ] Dado que el agente responde con CC, entonces el correo enviado tiene el asunto «Re: …», el CC y las cabeceras del hilo, y el cliente lo ve en el mismo hilo.
- [ ] Dado que la contraseña dejó de valer, entonces la salud de la bandeja pasa a caída, se avisa una vez y omni deja de intentar hasta reconectar.
- [ ] Dado una respuesta automática de vacaciones, entonces no recibe la respuesta automática de la bandeja ni dispara reglas de conversación creada.
- [ ] Dado un servidor IMAP en `10.0.0.5` sin `EMAIL_ALLOW_PRIVATE_NETWORK`, entonces la conexión se rechaza con un error claro.

## 13. Rollout

- `EMAIL_ENABLED` (por defecto verdadero) para poder apagar el canal; `EMAIL_POLL_INTERVAL` (60 s), `EMAIL_ALLOW_PRIVATE_NETWORK` (falso).
- Migración aditiva. Sin cambios para bandejas existentes.
- Guía de prueba local con el servidor falso y con un buzón real de Gmail (contraseña de aplicación).

## 14. Clarificaciones

- P: ¿Email con OAuth? → R: IMAP/SMTP + OAuth de Google para buzones en el MVP; Microsoft después (Diego, 2026-12-05, spec 0000).
- P: ¿Las 8 recomendaciones de §15? → R: «Apruebo las 8» (Diego, 2026-12-20). OAuth de Google queda para un segundo PR de esta spec.

## 15. Preguntas abiertas

1. **P1 · Google por OAuth.** El MVP pedía IMAP/SMTP y OAuth de Google. Google pide revisar la app para el permiso de correo, y en self-hosted cada instalación tiene que crear su propia app en Google Cloud. → Recomiendo hacer **IMAP/SMTP con contraseña de aplicación en esta spec** (sirve para Gmail, Outlook.com, Yahoo y cualquier hosting) y **OAuth de Google en un segundo PR** de la misma spec, con su guía.
2. **P2 · Dirección de reenvío.** Chatwoot da una dirección propia por bandeja para reenviar el correo, pero necesita un servicio de correo entrante. → Recomiendo **no hacerla ahora** (estaba en Después); IMAP cubre el caso.
3. **P3 · Qué correo se trae.** Chatwoot trae lo de ayer y hoy en cada pasada. → Recomiendo traer **solo el correo que llega después de conectar**, cada minuto, sin marcarlo como leído ni moverlo. Opcional al conectar: «traer también los últimos 7 días».
4. **P4 · Un hilo, una conversación.** Chatwoot abre una conversación por cada correo nuevo, aunque la persona ya tenga otra abierta. omni tiene una conversación activa por persona y bandeja (ADR-0029). → Recomiendo **mantener la regla de omni**: un correo nuevo de alguien con una conversación activa entra en ella (con su asunto a la vista), y una respuesta a un correo de una conversación resuelta la reabre si está dentro de la ventana de reapertura de la bandeja, igual que en los demás canales. Cada respuesta del agente contesta al último correo del cliente, así el hilo se ve bien en su programa.
5. **P5 · Contacto.** → Recomiendo unir el correo al **contacto de la empresa con esa dirección** (ya es única por empresa), aunque haya llegado por otro canal; si no existe, crearlo con el nombre del remitente.
6. **P6 · Mostrar el correo.** → Recomiendo HTML **saneado en el servidor y dentro de un iframe aislado**, con **imágenes remotas bloqueadas** hasta que el agente pulse «Cargar imágenes» (evita píxeles que avisan al remitente que se leyó) y la parte citada plegada.
7. **P7 · Caja de respuesta.** → Recomiendo **CC y CCO** editables por respuesta (precargados con el CC del cliente), **asunto** «Re: …» editable, casilla **«Citar el correo anterior»** marcada por defecto, formato básico, y nombre del remitente a elección de la bandeja: **«Ana de Empresa»** (por defecto) o solo **«Empresa»**. Firma por agente, después.
8. **P8 · Respuestas automáticas y rebotes.** → Recomiendo guardar las respuestas automáticas (vacaciones, «recibimos tu correo») y los rebotes en la conversación, **marcados**, pero que **no** reciban la respuesta automática de la bandeja (spec 0031), no disparen reglas de conversación creada ni abran un SLA, para evitar bucles entre dos contestadores.

## 16. Notas de implementación

Decisiones tomadas al implementar, dentro de lo aprobado:

- **Un buzón, una bandeja de toda la instalación.** La conexión activa es única por proveedor y cuenta en toda la instalación (como un número de WhatsApp): el mismo buzón no puede estar en dos empresas. El error es el que ya existía (`already_connected` / `external_id_in_use`), así que no se añadió `email_address_taken`.
- **Lectura desde el momento de conectar.** Al verificar el buzón, omni guarda en la conexión dónde estaba la Bandeja de entrada (`UIDVALIDITY` y el siguiente UID); la primera lectura empieza ahí, así no se pierde el correo que llega entre conectar y la primera pasada. Con «últimos 7 días» empieza antes.
- **Ruta del HTML.** `GET /conversations/{id}/messages/{message_id}/email` (en lugar de `.../email-html`), con el parámetro en snake_case como el resto de la API. Los jobs se llaman `channels.poll` (global) y `channels.pull` (por buzón), porque la lectura programada es del módulo channels y sirve a cualquier proveedor que se lea en vez de recibir webhooks.
- **Error extra al conectar.** `email_insecure_connection` cuando el servidor no usa SSL/TLS ni STARTTLS y la instalación no permite conexiones sin cifrar (`EMAIL_ALLOW_PRIVATE_NETWORK`).
- **Credenciales rechazadas.** Tres accesos IMAP rechazados seguidos marcan las credenciales como no válidas; un rechazo de login SMTP al enviar las marca en el acto. En ambos casos se deja de leer hasta que el admin las actualiza.
- **Cuerpo y original.** La tarjeta muestra el texto sin la parte citada; el correo completo (con lo citado y su formato) se abre con **Ver correo original** dentro del iframe aislado (`sandbox` sin scripts ni mismo origen, CSP sin red, enlaces en pestaña nueva sin referer). Las imágenes `cid:` llegan como adjuntos.
- **Orden de llegada.** Los correos de una misma pasada se procesan en paralelo, igual que los webhooks: dos correos que llegan casi a la vez pueden mostrarse en otro orden.

Queda para después:

- OAuth de Google y de Microsoft 365 (segundo PR de esta spec; Microsoft ya casi no acepta contraseñas).
- Formato básico en la caja de respuesta (negrita, cursiva, enlaces, listas): por ahora la respuesta es texto plano, con la cita del correo anterior.
- El asunto en la vista previa de la lista de conversaciones.
- Firma por agente.
