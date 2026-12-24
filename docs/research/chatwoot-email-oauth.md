# Chatwoot: correo con Google y Microsoft (OAuth) · v4.21.0

Comportamiento observado en el código abierto (sin `enterprise/`). Solo comportamiento y diseño; nada de código.

## Qué hace

- **Configuración de la instalación**: una app de Google (`GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`) y una de Microsoft (`AZURE_APP_ID`, `AZURE_APP_SECRET`) para toda la instalación (`app/controllers/concerns/google_concern.rb`, `microsoft_concern.rb @v4.21.0`). Microsoft usa el inquilino `common`.
- **Permisos pedidos**: Google `email profile https://mail.google.com/`; Microsoft `offline_access IMAP.AccessAsUser.All SMTP.Send openid profile email`. Google con `access_type=offline` y `prompt=consent` para recibir siempre un token de renovación.
- **Inicio** (`app/controllers/api/v1/accounts/google/authorizations_controller.rb @v4.21.0`): devuelve la URL del proveedor; el `state` es un id firmado de la cuenta y además se guarda en una cookie firmada de 15 minutos (`app/controllers/concerns/oauth_browser_state.rb`). Sin PKCE.
- **Vuelta** (`app/controllers/oauth_callback_controller.rb @v4.21.0`): compara el `state` con la cookie, cambia el código por tokens, **lee el id_token sin verificar la firma** y toma el correo (en Microsoft `preferred_username` o `upn` como usuario de IMAP y SMTP, porque Exchange rechaza alias). Si ya existe una bandeja con ese correo en la cuenta la reutiliza y le pone los tokens nuevos; si no, crea la bandeja con el nombre de la persona. Fija IMAP `imap.gmail.com` u `outlook.office365.com` puerto 993 y guarda `access_token`, `refresh_token` y una expiración de una hora fija.
- **Uso**: IMAP y SMTP con XOAUTH2 (`app/services/imap/google_fetch_email_service.rb`, `app/mailers/conversation_reply_mailer_helper.rb @v4.21.0`). Antes de cada lectura renueva el token si vence en menos de 5 minutos y guarda el nuevo (`app/services/base_refresh_oauth_token_service.rb @v4.21.0`).
- **Fallos** (`app/models/concerns/reauthorizable.rb @v4.21.0`): cuenta los errores de autorización en Redis; a los 2 marca la bandeja «necesita volver a conectar», avisa por correo a los administradores y la pantalla muestra **Volver a conectar**, que repite el mismo flujo.

## Problemas que vemos

1. El `state` es el id firmado de la cuenta: no lleva quién empezó ni para qué bandeja, y sin PKCE un código robado se puede canjear con el secreto de la app.
2. Si el correo ya existe, la vuelta pisa la bandeja sin preguntar, aunque la persona quería crear otra o la bandeja era de contraseña.
3. La renovación lee, renueva y guarda sin bloqueo: dos lecturas a la vez renuevan dos veces y la última escritura gana; si el proveedor rota el token de renovación, el perdedor puede quedar guardado.
4. La expiración se fija en una hora en vez de usar la que devuelve el proveedor.
5. Los tokens quedan en `provider_config` en texto dentro de la base.
6. Dos errores en Redis bastan para marcar la bandeja, aunque sea un corte de red del proveedor.

## Qué tomamos

Una app por instalación con los mismos permisos, el botón **Conectar con Google / Microsoft** al crear una bandeja de correo, IMAP y SMTP con XOAUTH2 a los servidores fijos de cada proveedor, el usuario de Microsoft por `preferred_username`, la renovación antes de vencer y **Volver a conectar** cuando el proveedor ya no acepta el token.

Libredesk (fork `pdf3rn/libredesk`, AGPL, solo comportamiento): pide el id y el secreto de la app por bandeja y ofrece en Microsoft un modo «solo app» sin persona; guarda los tokens renovados solo si las credenciales guardadas no cambiaron desde la lectura. Tomamos esa comparación al guardar.
