# Chatwoot: canal de correo

> Referencia de comportamiento para la spec 0035. Chatwoot v4.20.3. Solo se leyó código fuera de `enterprise/`. Se cita como `ruta:línea @v4.20.3`.

## 1. Cómo se conecta un buzón

- Un canal de correo guarda la dirección del buzón, los datos de IMAP (servidor, puerto, SSL, usuario, contraseña, tipo de autenticación) y los de SMTP (servidor, puerto, STARTTLS o TLS, usuario, contraseña, verificación del certificado), cada parte con su interruptor (`app/models/channel/email.rb:1-30 @v4.20.3`).
- Las contraseñas se cifran **solo si** la instalación configuró claves (`app/models/channel/email.rb:44-48 @v4.20.3`).
- Tres formas de conectar: IMAP/SMTP con contraseña, **Google** y **Microsoft** por OAuth (`provider`, `app/models/channel/email.rb:63-69 @v4.20.3`; pantallas en `app/javascript/dashboard/routes/dashboard/settings/inbox/channels/emailChannels/`).
- También crea una **dirección de reenvío** aleatoria por bandeja (`forward_to_email`, `app/models/channel/email.rb:78-80 @v4.20.3`), que recibe correo por Action Mailbox detrás de un servicio de entrada (relay, Mailgun, Postmark, SES…; `config/environments/production.rb:97-103 @v4.20.3`). Exige configurar un dominio de entrada y un proveedor.
- Tras 10 errores de autorización la bandeja queda marcada para **reautorizar** y deja de leer (`app/models/channel/email.rb:42 @v4.20.3`, `app/jobs/inboxes/fetch_imap_email_inboxes_job.rb:19-20 @v4.20.3`).
- Los servidores IMAP y SMTP se abren con un cliente propio que bloquea direcciones internas (`lib/safe_mail_server/imap_client.rb:1-5 @v4.20.3`).

## 2. Cómo lee el correo (IMAP)

- **Cada minuto** un job recorre todas las bandejas de correo con IMAP activo y encola la lectura de cada una (`config/schedule.yml:40-44 @v4.20.3`, `app/jobs/inboxes/fetch_imap_email_inboxes_job.rb:6-12 @v4.20.3`).
- La lectura toma un **cerrojo en Redis** de 5 minutos por bandeja (`app/jobs/inboxes/fetch_imap_emails_job.rb:34-41 @v4.20.3`).
- Abre `INBOX`, busca con `SINCE` desde **ayer** (o N días) y trae hasta **500** mensajes por pasada (`app/services/imap/base_fetch_email_service.rb:4,143,159 @v4.20.3`).
- Primero baja solo las cabeceras para saber el `Message-ID` y saltar los que ya tiene; después baja cada correo con `BODY.PEEK[]`, que **no lo marca como leído** (`base_fetch_email_service.rb:67-68,123 @v4.20.3`).
- Salta sus propios correos de aviso (`base_fetch_email_service.rb:123 @v4.20.3`) y los mensajes que un agente borró en los últimos 2 días (`app/services/imap/deleted_message_tracker.rb:1-30 @v4.20.3`).
- Un correo que falla 3 veces en 6 horas se deja de intentar (contador en caché), con 60 s de tiempo máximo por correo (`fetch_imap_emails_job.rb:83-114 @v4.20.3`).
- Al guardar, un **cerrojo consultivo de PostgreSQL** por bandeja y `Message-ID` evita duplicados entre lecturas solapadas (`app/mailboxes/imap/imap_mailbox.rb:46-55 @v4.20.3`).

## 3. A qué conversación va cada correo

Prueba en orden (`app/services/mailbox/conversation_finder.rb:2-7 @v4.20.3`):

1. Dirección `reply+<uuid de la conversación>@dominio` (solo con dirección de entrada propia).
2. `In-Reply-To`: un `Message-ID` que Chatwoot generó (`conversation/<uuid>/messages/<id>@…`) o el de un mensaje guardado de esa bandeja.
3. `References`: lo mismo con cada referencia.
4. Si nada coincide, **conversación nueva**, aunque el remitente ya tenga otra abierta.

- Una respuesta a un correo reenviado por un agente empieza conversación nueva con quien lo recibió (`in_reply_to_strategy.rb:42-46 @v4.20.3`).
- El contacto se busca por **email** en la cuenta y, si no existe, se crea con el nombre del remitente o la parte antes de la `@` (`new_conversation_strategy.rb:33-48 @v4.20.3`, `app/mailboxes/mailbox_helper.rb:91-106 @v4.20.3`).
- Guarda asunto, `In-Reply-To` y si es respuesta automática en la conversación (`new_conversation_strategy.rb:52-66 @v4.20.3`).

## 4. Cómo guarda y muestra el correo

- El mensaje guarda el texto sin la parte citada (recortada con la librería `email_reply_trimmer`) y aparte el HTML y el texto completos, más cabeceras, CC y CCO (`app/presenters/mail_presenter.rb:42-70 @v4.20.3`, `app/mailboxes/mailbox_sanitizer.rb:6-26 @v4.20.3`). Texto cortado a 150 000 caracteres.
- Las imágenes incrustadas (`cid:`) se suben y se reemplazan en el HTML; el resto van como adjuntos (`mailbox_helper.rb:16-80 @v4.20.3`).
- La interfaz muestra el HTML **saneado en la misma página** (no en un iframe), con un botón para ver la parte citada y otro para expandir correos largos (`app/javascript/dashboard/components-next/message/bubbles/Email/Index.vue:31,140-195 @v4.20.3`).

## 5. Cómo responde (SMTP)

- Envía por el SMTP del buzón; sin SMTP propio usa el de la instalación (`app/mailers/conversation_reply_mailer.rb:38-44 @v4.20.3`).
- Asunto: el del primer correo, con `Re:` desde la segunda respuesta; si no hay, `[#número] …` (`conversation_reply_mailer.rb:122-128 @v4.20.3`).
- `Message-ID` propio `conversation/<uuid>/messages/<id>@dominio`, `In-Reply-To` al último correo del cliente y `References` con el hilo (`conversation_reply_mailer.rb:152-178 @v4.20.3`).
- CC y CCO por mensaje, que escribe el agente en la caja de respuesta (`conversation_reply_mailer.rb:185-195 @v4.20.3`; `app/javascript/dashboard/components/widgets/conversation/ReplyEmailHead.vue`).
- Nombre del remitente «amable» (agente de la empresa) o «profesional» (la empresa) según la bandeja (`conversation_reply_mailer.rb:92-104 @v4.20.3`).
- Firma por agente (`app/models/user.rb`, `message_signature`).

## 6. Respuestas automáticas y rebotes

- Marca como respuesta automática un correo con `Auto-Submitted` distinto de `no` o `X-Autoreply: yes` (`mail_presenter.rb:169-170,203-208 @v4.20.3`), y detecta rebotes (`mail_presenter.rb:173-174 @v4.20.3`).
- A una respuesta automática **no** le contesta con los mensajes automáticos de la bandeja (`app/services/message_templates/hook_execution_service.rb:6 @v4.20.3`) y las reglas de «conversación creada/abierta» la ignoran (`app/listeners/automation_rule_listener.rb:42-43,100-107 @v4.20.3`).
- Un rebote sin remitente válido se descarta (`app/mailboxes/incoming_email_validity_helper.rb:4-12 @v4.20.3`).

## 7. Problemas que omni evita

| Chatwoot | Problema | omni |
|---|---|---|
| Lee con `SINCE ayer` y compara `Message-ID` en cada pasada | Trabajo repetido; un correo sin `Message-ID` se pierde | Cursor por `UIDVALIDITY` + `UID`; deduplicación por constraint único |
| Cerrojo en Redis por bandeja | Corrección dependiente de Redis | Fila de estado por buzón con `FOR UPDATE SKIP LOCKED` |
| Contador de fallos en caché | Se pierde al reiniciar | Recibo con intentos en la base (como los webhooks) |
| Cifrado opcional | Contraseñas en claro si falta la clave | Cifrado obligatorio (`integrations`) |
| HTML en la página | Un fallo del saneador expone la sesión del agente | HTML saneado en servidor **y** iframe aislado sin scripts |
| Conversación nueva por cada correo sin cabeceras | Choca con la regla de omni de una conversación activa por contacto y bandeja (ADR-0029) | Ver spec 0035 P4 |
