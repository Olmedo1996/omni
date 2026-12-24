# Correo: configuración paso a paso

> Coste: **gratis** (usas tu buzón de siempre). Tiempo: ~5 minutos con Gmail, 2 minutos con el servidor falso.
> Estado en omni: spec 0035 (usuario y contraseña) y spec 0044 (Conectar con Google o Microsoft). Activado por defecto (`EMAIL_ENABLED=true`).

Omni lee un buzón por **IMAP** y responde por **SMTP**, con la misma cuenta. No hace falta ningún webhook ni URL pública: omni revisa el buzón cada `EMAIL_POLL_INTERVAL` (60 s por defecto). Lee sin marcar nada como leído, sin mover ni borrar correos: tu programa de correo sigue viendo lo mismo.

## Paso 0 · Probar sin buzón real (servidor falso)

1. En `.env`: `EMAIL_ALLOW_PRIVATE_NETWORK=true` (el servidor falso escucha en 127.0.0.1). Opcional: `EMAIL_POLL_INTERVAL=15s` para no esperar el minuto.
2. En una terminal: `make email-fake`. Imprime los datos del buzón falso:
   - dirección y usuario `soporte@empresa.test`, contraseña `clave-dev`;
   - IMAP `127.0.0.1:1143`, SMTP `127.0.0.1:2525`, seguridad «Sin cifrar»;
   - su API de control en `http://127.0.0.1:9096`.
3. En otra: `make dev`.
4. En omni: **Ajustes → Bandejas → Nueva → Correo**. Proveedor «Otro servidor», dirección y contraseña de arriba, y en **Servidores** los hosts y puertos, con seguridad «Sin cifrar (solo pruebas)». Ponle nombre y márcate como miembro.
5. Simula que un cliente escribe:
   ```bash
   curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","name":"Ana Paz","subject":"Pedido 42","text":"Hola, ¿dónde está mi pedido?","cc":["jefe@cliente.test"]}'
   curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","subject":"Con formato","text":"Hola","html":"<p>Hola <b>Ana</b></p><img src=\"https://example.com/p.png\">"}'
   curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","subject":"Adjunto","text":"Va el PDF","file":"document"}'
   curl -X POST localhost:9096/_fake/inbound -d '{"from":"ana@cliente.test","subject":"Fuera de la oficina","text":"Vuelvo el lunes","auto_reply":true}'
   ```
   En menos de un intervalo aparece la conversación, con el asunto, el remitente y el CC. En el correo con formato, **Ver correo original** lo abre aislado, con las imágenes externas bloqueadas hasta **Cargar imágenes**.
6. Responde desde omni: arriba del texto verás **Para**, **CC** (con el CC del cliente), **Añadir CCO**, el **Asunto** («Re: …») y **Citar el correo anterior**. Mira lo que salió: `curl localhost:9096/_fake/sent` (cabeceras `In-Reply-To`, `References`, `Message-ID` y el texto citado).
7. Simula que cambian la contraseña: `curl -X POST localhost:9096/_fake/password -d '{"password":"otra"}'`. Tras tres intentos rechazados seguidos omni deja de leer (para que el proveedor no bloquee la cuenta) y la pestaña **Conexión** pide credenciales nuevas: escribe `otra` en **Actualizar credenciales**.

### Paso 0b · Probar «Conectar con Google / Microsoft» con el servidor falso

El mismo `make email-fake` hace de Google y de Microsoft falsos.

1. En `.env`, además de `EMAIL_ALLOW_PRIVATE_NETWORK=true`: `EMAIL_OAUTH_DEV_URL=http://127.0.0.1:9096`. Reinicia `make dev`.
2. En omni: **Ajustes → Bandejas → Nueva → Correo → Siguiente**. Arriba aparecen **Conectar con Google** y **Conectar con Microsoft**.
3. Pulsa **Conectar con Google**: se abre la página del Google falso. Pulsa **Permitir**. Vuelves a la bandeja nueva `soporte@empresa.test` con el aviso «Buzón conectado». Si ya tenías esa dirección conectada con contraseña, el aviso dice que la abras y uses Volver a conectar: archívala antes para probar.
4. Manda un correo con el `curl` del paso 0 y respóndelo: entra y sale igual, pero omni entra con el token, sin contraseña.
5. Renovación: `curl -X POST localhost:9096/_fake/oauth -d '{"expires_in":60}'`, vuelve a conectar y espera unos minutos: omni renueva el token solo antes de cada lectura.
6. El dueño quita el acceso: `curl -X POST localhost:9096/_fake/oauth -d '{"revoke":true}'`. Tras unos intentos la pestaña **Conexión** dice que el canal rechazó el acceso. Pulsa **Volver a conectar con Google** y **Permitir**: vuelve a leer, con las mismas conversaciones.
7. **Cancelar** en la página falsa te devuelve al formulario con «Cancelaste el inicio de sesión».

## Paso 1 · Gmail o Google Workspace

> Si la instalación tiene la app de Google configurada (paso 6), usa **Conectar con Google**: no hace falta contraseña de aplicación. Lo de abajo es para conectar con contraseña.

1. Activa la **verificación en dos pasos** en la cuenta de Google del buzón.
2. Crea una **contraseña de aplicación** (Cuenta de Google → Seguridad → Contraseñas de aplicaciones). Google muestra 16 letras: esa es la contraseña para omni, no la de siempre.
3. En Google Workspace, el administrador tiene que permitir IMAP (Consola de administración → Gmail → Acceso del usuario final).
4. En omni: **Nueva → Correo**, proveedor «Gmail o Google Workspace», la dirección y la contraseña de aplicación. Los servidores (`imap.gmail.com:993` y `smtp.gmail.com:465`, SSL/TLS) ya vienen puestos.

## Paso 2 · Outlook, Yahoo, iCloud u otro servidor

- **Yahoo** e **iCloud**: igual que Gmail, con una contraseña de aplicación creada en la seguridad de la cuenta. Elige el proveedor y los servidores se completan solos.
- **Outlook o Microsoft 365**: Microsoft dejó de aceptar contraseñas en IMAP y SMTP para la mayoría de las cuentas. Solo funciona si el administrador de Microsoft 365 dejó la autenticación básica activa para ese buzón. Si la instalación tiene la app de Microsoft configurada (paso 6), usa **Conectar con Microsoft**.
- **Tu propio servidor** (cPanel, Zimbra, Dovecot…): proveedor «Otro servidor» y los datos que te dé tu hosting. Usa siempre SSL/TLS (puerto 993 para IMAP, 465 para SMTP) o STARTTLS (587). Si el servidor está en tu red interna, la instalación necesita `EMAIL_ALLOW_PRIVATE_NETWORK=true`.
- **Usuario distinto de la dirección**: algunos servidores piden otro usuario; está en **Servidores → Usuario IMAP / Usuario SMTP**. Si el SMTP usa otra contraseña, escríbela en **Contraseña SMTP**.
- **Correo a importar al conectar**: «Solo el correo que llegue desde ahora» (por defecto) o también el de los últimos 7 días.

Al guardar, omni entra en los dos servidores. Si algo falla te dice cuál: «El servidor de entrada (IMAP) rechazó el usuario o la contraseña», «El servidor de salida (SMTP)…», «No se pudo conectar con el servidor de correo» o «necesita SSL/TLS o STARTTLS». No se guarda nada hasta que los dos respondan.

## Paso 6 · Conectar con Google o Microsoft (OAuth)

Quien instala omni crea una app en cada proveedor una sola vez; después cualquier administrador conecta buzones con un clic. Sin estas variables los botones no aparecen.

**Google** (Google Cloud Console):
1. Crea un proyecto (no hace falta activar la Gmail API: omni usa IMAP y SMTP). En **APIs y servicios → Pantalla de consentimiento** elige «Externo» (o «Interno» si todos los buzones son de tu Workspace) y agrega el permiso `https://mail.google.com/`.
2. **Credenciales → Crear credenciales → ID de cliente de OAuth → Aplicación web**. En **URI de redireccionamiento autorizados**: `https://<tu dominio>/api/v1/email-oauth/google/callback` (es `APP_PUBLIC_URL` + esa ruta).
3. En `.env`: `EMAIL_OAUTH_GOOGLE_CLIENT_ID` y `EMAIL_OAUTH_GOOGLE_CLIENT_SECRET`.
4. Mientras la app esté «en pruebas», solo entran las cuentas que agregues como usuarios de prueba, y Google pide volver a conectar cada 7 días. Para buzones de fuera de tu organización Google exige verificar la app por el permiso de correo.

**Microsoft** (Microsoft Entra, Registros de aplicaciones):
1. **Nuevo registro**, cuentas de «cualquier directorio y cuentas personales» (o solo tu organización). URI de redirección **Web**: `https://<tu dominio>/api/v1/email-oauth/microsoft/callback`.
2. **Permisos de API → Agregar → API que usa mi organización → Office 365 Exchange Online**: delegados `IMAP.AccessAsUser.All` y `SMTP.Send`; y de Microsoft Graph `offline_access`, `openid`, `email`, `profile`.
3. **Certificados y secretos → Nuevo secreto de cliente**.
4. En `.env`: `EMAIL_OAUTH_MICROSOFT_CLIENT_ID`, `EMAIL_OAUTH_MICROSOFT_CLIENT_SECRET` y, para limitarlo a tu organización, `EMAIL_OAUTH_MICROSOFT_TENANT` (el id o dominio del inquilino).
5. El buzón tiene que tener **SMTP autenticado** activo (Centro de administración de Microsoft 365 → usuario → Correo → Aplicaciones de correo).

Qué hace omni: pide los permisos con PKCE, guarda el token de renovación cifrado como cualquier credencial, renueva el de acceso antes de que venza y, si el proveedor lo revoca, marca la bandeja como «credenciales rechazadas» con el botón **Volver a conectar**. Si esa dirección ya tiene una bandeja, no crea otra.

## Cómo se ve y cómo responde

- **Una conversación por persona y bandeja**, como en los demás canales: un correo nuevo de alguien con una conversación abierta entra en ella, y su asunto se ve en la tarjeta del correo.
- **Contacto**: si ya existe un contacto con esa dirección (creado a mano o por otro canal), el correo le llega a él.
- **Respuestas automáticas** (fuera de la oficina) y **correos no entregados** se guardan marcados y **no activan reglas de automatización** ni respuestas automáticas, para no crear bucles.
- **Tu respuesta** sale desde el buzón, con el nombre según el ajuste de la bandeja (**General → Nombre del remitente**): «Ana de Empresa» o solo «Empresa». Contesta al último correo del cliente, así su programa la muestra en el mismo hilo.
- **Adjuntos**: los del cliente se descargan como en los demás canales (según los tipos que acepta la bandeja); los tuyos van en el mismo correo.
- El texto del cliente se muestra sin la parte citada; el correo completo, con lo citado y su formato, está en **Ver correo original**.

## Problemas frecuentes

| Qué ves | Por qué | Qué hacer |
| --- | --- | --- |
| «rechazó el usuario o la contraseña» con Gmail | Usaste la contraseña normal | Crea una contraseña de aplicación (paso 1) |
| La conexión dice que las credenciales no valen | El proveedor rechazó tres accesos seguidos (contraseña cambiada o revocada) | **Conexión → Actualizar credenciales** con la contraseña nueva |
| No llega nada | El correo llegó antes de conectar, o a otra carpeta | Omni lee solo la Bandeja de entrada y desde que conectaste (o 7 días) |
| «está en una red privada» | El servidor resuelve a una IP interna | En instalaciones propias, `EMAIL_ALLOW_PRIVATE_NETWORK=true` |
| El mismo buzón en otra empresa | Un buzón se conecta a una sola bandeja de toda la instalación | Desconéctalo allí primero |

Para apagar el canal en toda la instalación: `EMAIL_ENABLED=false` y reinicia.
