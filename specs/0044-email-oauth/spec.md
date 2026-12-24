# 0044 · Correo con Google y Microsoft (OAuth)

**Estado:** Approved · **Módulo dueño:** inboxes (flujo) y channels/email (IMAP y SMTP) · **Fecha:** 2026-12-24

## 1. Problema
El canal de correo (spec 0035) solo conecta buzones con usuario y contraseña de aplicación. Gmail pide verificación en dos pasos y una contraseña de aplicación que muchas personas no saben crear, y Microsoft 365 ya casi no acepta contraseñas en IMAP y SMTP. Conectar con **Iniciar sesión con Google / Microsoft** es lo que esperan. Análisis de Chatwoot: [`docs/research/chatwoot-email-oauth.md`](../../docs/research/chatwoot-email-oauth.md).

## 2. Objetivos / No objetivos
**Objetivos**
- Botones **Conectar con Google** y **Conectar con Microsoft** al crear una bandeja de correo, visibles solo si la instalación tiene la app de ese proveedor.
- IMAP y SMTP con XOAUTH2 a los servidores de cada proveedor; el resto del canal (lectura, hilos, envío, adjuntos, salud) igual que con contraseña.
- Renovar el token antes de que venza, sin dos renovaciones pisándose.
- **Volver a conectar** en la bandeja cuando el proveedor deja de aceptar el token.
- Probarlo todo en local con el servidor de correo falso.

**No objetivos**
- App de Google o Microsoft por empresa (una por instalación, §15 P1).
- Pasar una bandeja existente de contraseña a OAuth (se crea otra o se reconecta con contraseña).
- Modo «solo app» de Microsoft (sin persona, permiso de administrador del inquilino).
- Gmail API o Microsoft Graph para leer y enviar: seguimos con IMAP y SMTP.

## 3. Actores, tenant y permisos
- Inicia y termina el flujo una persona con `inboxes.manage` de la empresa de su sesión. La empresa sale de la sesión, nunca del `state` ni de la URL.
- La vuelta del proveedor llega al navegador de la misma persona: la sesión tiene que ser la misma persona y la misma empresa que empezaron; si no, se rechaza.
- Volver a conectar: la misma permisión, sobre una bandeja de correo OAuth activa de su empresa.

## 4. Flujos
### Principal: nueva bandeja
1. **Ajustes → Bandejas → Nueva → Correo**: arriba los botones de los proveedores configurados y abajo el formulario de siempre.
2. `POST /api/v1/email-oauth/{provider}/start` guarda el intento (hash del state, verificador PKCE, persona, empresa, bandeja si reconecta; 10 minutos) y devuelve la URL del proveedor. El navegador va ahí.
3. El proveedor vuelve a `GET /api/v1/email-oauth/{provider}/callback?code&state`. Omni borra el intento (un solo uso), cambia el código por tokens fuera de toda transacción, lee el correo del id_token y prueba IMAP y SMTP con el token.
4. Crea la bandeja «Correo · <dirección>» con los servidores del proveedor, la persona como miembro y redirige a la bandeja (`/settings/inboxes/<id>?connected=1`).

### Volver a conectar
Desde la pestaña Conexión de una bandeja OAuth: el mismo flujo con la bandeja en el intento. A la vuelta, si la dirección es la misma, se reemplazan las credenciales (vuelven a válidas y se pide una revisión de salud); si es otra, se rechaza con `other_account`.

### Fallos (redirigen a la pantalla de origen con `?oauth_error=<código>`)
`denied` (la persona canceló), `expired` (intento vencido o ya usado), `wrong_session`, `exchange_failed`, `no_refresh_token`, `no_email`, `already_connected` (la dirección ya tiene una bandeja activa: usa Volver a conectar), `other_account`, `imap_login_failed` / `smtp_login_failed` (la cuenta no tiene IMAP o SMTP habilitado), `limit_reached`.

## 5. Reglas de negocio e invariantes
- Proveedores fijos:
  - **Google**: `https://accounts.google.com/o/oauth2/v2/auth`, `https://oauth2.googleapis.com/token`, permisos `openid email profile https://mail.google.com/`, `access_type=offline`, `prompt=consent`; IMAP `imap.gmail.com:993` TLS, SMTP `smtp.gmail.com:465` TLS; usuario = `email`.
  - **Microsoft**: `https://login.microsoftonline.com/<inquilino>/oauth2/v2.0/authorize|token` (inquilino `common` por defecto), permisos `openid email profile offline_access https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send`; IMAP `outlook.office365.com:993` TLS, SMTP `smtp.office365.com:587` STARTTLS; usuario = `preferred_username` (Exchange no acepta alias), dirección = `email` o, si falta, `preferred_username`.
- PKCE S256 siempre, además del secreto de la app.
- El id_token llega directo del proveedor por TLS en el canje: se lee sin verificar la firma (OpenID Connect Core §3.1.3.7) y solo para la dirección; Google exige `email_verified`.
- Sin token de renovación no se crea la bandeja (`no_refresh_token`).
- Credenciales (selladas como todas): token de renovación, token de acceso y su vencimiento. En la configuración, visible: `auth` = `google` | `microsoft` y los servidores fijos.
- El token de acceso se renueva si vence en menos de 2 minutos. Si el proveedor responde `invalid_grant`, cuenta como contraseña rechazada (mismo camino de la spec 0035 y 0023: credenciales inválidas, alerta de salud, Volver a conectar).
- Si el proveedor devuelve un token de renovación nuevo, se guarda; si no, se conserva el anterior.

## 6. Concurrencia e idempotencia
- El intento se consume con `DELETE … RETURNING`: una vuelta repetida (doble clic, recarga) responde `expired`.
- Renovación: se lee y renueva fuera de transacción; para guardar, una transacción bloquea la fila de credenciales (`FOR UPDATE`) y guarda solo si el token de renovación guardado sigue siendo el que se usó. Si otro proceso ya renovó, se usan los suyos. El nuevo de Microsoft no invalida el anterior al instante, así que dos renovaciones a la vez no rompen la bandeja.
- Crear la bandeja usa el camino de `Create` (bloqueos de empresa, límite de bandejas, cuenta ya usada).

## 7. Contratos
- `GET /api/v1/email-oauth/providers` → `{providers: ["google","microsoft"]}` (solo los configurados).
- `POST /api/v1/email-oauth/{provider}/start` `{inbox_id?}` → `200 {url}`; `404` proveedor no configurado; `422 not_oauth_inbox` si la bandeja no es OAuth de ese proveedor; `429` con el límite de conexión de bandejas.
- `GET /api/v1/email-oauth/{provider}/callback` → `302` a la bandeja o a la pantalla de origen con el código de §4.
- Configuración: `EMAIL_OAUTH_GOOGLE_CLIENT_ID`, `EMAIL_OAUTH_GOOGLE_CLIENT_SECRET`, `EMAIL_OAUTH_MICROSOFT_CLIENT_ID`, `EMAIL_OAUTH_MICROSOFT_CLIENT_SECRET`, `EMAIL_OAUTH_MICROSOFT_TENANT` (por defecto `common`). URL de vuelta a registrar: `APP_PUBLIC_URL/api/v1/email-oauth/<proveedor>/callback`.
- Solo desarrollo: `EMAIL_OAUTH_DEV_URL` apunta los dos proveedores al servidor falso (y sus servidores IMAP y SMTP a `EMAIL_OAUTH_DEV_IMAP` / `EMAIL_OAUTH_DEV_SMTP`); exige `EMAIL_ALLOW_PRIVATE_NETWORK=true` y se rechaza con `APP_ENV=production`.

## 8. Datos
Tabla `email_oauth_attempts`: `state_hash` (PK), `tenant_id`, `user_id`, `provider`, `inbox_id` (nulo si es nueva), `verifier`, `expires_at`, `created_at`. El verificador no se sella: sin el código (que solo recibe el navegador) y el secreto de la app no sirve, y dura 10 minutos. RLS por empresa. Un trabajo diario borra los vencidos.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| State | id firmado de la cuenta + cookie | intento guardado con persona, empresa y bandeja, un solo uso, PKCE | evita canjear códigos robados y saber para qué bandeja era |
| Correo ya conectado | pisa la bandeja existente | `already_connected`, se usa Volver a conectar | no cambiar una bandeja sin que la persona lo pida |
| Renovación | sin bloqueo, vencimiento fijo de 1 h | bloqueo y comparación al guardar, vencimiento del proveedor | sin tokens rotados perdidos |
| Tokens guardados | `provider_config` sin cifrar | sellados con el keyring | igual que el resto de credenciales |
| Cuándo pedir reconexión | 2 errores en Redis | `invalid_grant` o el rechazo de IMAP/SMTP del camino de salud | un corte de red no desconecta la bandeja |

## 9. UX
- Formulario de correo: «Conectar con Google» y «Conectar con Microsoft» con su logo arriba; un separador «o con usuario y contraseña».
- Errores de vuelta con un aviso arriba del formulario, en palabras: por ejemplo «Esa dirección ya tiene una bandeja. Ábrela y usa Volver a conectar.»
- Pestaña Conexión de una bandeja OAuth: «Conectada con Google como soporte@…» y botón **Volver a conectar con Google**; no muestra campos de contraseña.

## 10. Observabilidad y auditoría
- Métrica `omni_email_oauth_total{provider,step,result}` (start, callback, refresh).
- Eventos de seguridad `inbox.oauth_connected`, `inbox.oauth_reconnected`, `inbox.oauth_failed` con el código; nunca tokens, códigos ni direcciones en los logs.

## 11. Tests
- Unitarios: URL de autorización (PKCE, permisos, prompt), lectura del id_token, presets y modo desarrollo, cliente SASL XOAUTH2.
- Integración con el servidor falso: crear con Google y con Microsoft, renovación al vencer, rotación del token de renovación, `invalid_grant` → credenciales inválidas → Volver a conectar, intento repetido, otra persona u otra empresa.
- Concurrencia: dos renovaciones a la vez guardan una y ambas leen.
- Aislamiento: `start` declarado con `inbox_id` de otra empresa (404) y el trabajo de limpieza; tabla `email_oauth_attempts`.
- E2E: crear la bandeja con el proveedor falso, recibir un correo y responderlo.

## 12. Criterios de aceptación
- [ ] Con la app de Google configurada, el botón aparece, el flujo crea la bandeja y llegan y salen correos con XOAUTH2.
- [ ] Sin configuración, no aparece ningún botón y el endpoint `start` responde 404.
- [ ] Un token vencido se renueva solo; uno revocado deja la bandeja con credenciales inválidas y Volver a conectar la arregla sin perder conversaciones.
- [ ] Volver a la URL de vuelta una segunda vez no crea nada.

## 13. Rollout
Sin flag: aparece cuando la instalación configura una app. Migración nueva compatible. Guía de cómo crear las apps en Google Cloud y en Microsoft Entra en `docs/guides/email/README.md`.

## 14. Clarificaciones
- P: ¿OAuth de Google y Microsoft para correo? → R: segundo PR de la spec 0035 (Diego, 2026-12-20), ahora como spec propia en la lista acordada (Diego, 2026-12-24).
- P: ¿Las 6 recomendaciones de §15? → R: aprobadas por la sesión según la regla de Diego «Continúa automáticamente» (2026-12-24).

## 15. Preguntas abiertas (aprobadas)
1. **P1 · App por instalación o por empresa.** → Por instalación, en variables de entorno (como Chatwoot). Libredesk la pide por bandeja, pero eso obliga a cada empresa a crear su app; en self-hosted quien instala ya es el dueño.
2. **P2 · Correo ya conectado.** → Rechazar con `already_connected` y ofrecer Volver a conectar; nunca pisar una bandeja.
3. **P3 · Leer con IMAP o con las API del proveedor.** → IMAP y SMTP con XOAUTH2: reutiliza todo el canal y sus pruebas.
4. **P4 · Firma del id_token.** → Leerlo sin verificar la firma porque llega del endpoint de token por TLS, y usarlo solo para la dirección.
5. **P5 · Microsoft inquilino.** → `common` por defecto, con `EMAIL_OAUTH_MICROSOFT_TENANT` para limitarlo a una organización.
6. **P6 · Pasar de contraseña a OAuth.** → Fuera de este alcance; se crea una bandeja nueva.

## 16. Decisiones de implementación
- El flujo vive en el módulo inboxes (`app/oauth.go`): crea con `Create` y reconecta con `ReplaceCredentials`, así hereda bloqueos, límite de bandejas, verificación de IMAP y SMTP y la revisión de salud. Los clientes de Google y Microsoft están en `channels/email/oauth` y bootstrap los adapta.
- Los campos `auth` y `oauth_*` del proveedor de correo son *generated*: las pantallas no los piden y el formulario de credenciales nuevas no los muestra. Host, puerto y seguridad dejan de ser obligatorios en la lista de campos (con OAuth son los del proveedor) y el proveedor sigue respondiendo `required` para una bandeja con contraseña.
- `Normalize` fija siempre los servidores del proveedor para `auth` google o microsoft, aunque la configuración traiga otros.
- La renovación (`email.Tokens`) corre antes de leer, enviar, descargar un adjunto y revisar la salud; guarda con `integrations.RenewCredentials`, que bloquea la conexión y no cambia la versión ni el estado de las credenciales.
- `invalid_grant` cuenta como contraseña rechazada: la lectura suma intentos fallidos y el envío marca las credenciales inválidas, como en la spec 0035.
- El servidor falso de correo (`cmd/fakeemail`, `emailtest.OAuth`) es también Google y Microsoft: página Permitir/Cancelar, PKCE, rotación del token de renovación en Microsoft y `/_fake/oauth` para vencer o revocar.
