# 0036 · Inicio de sesión en dos pasos (MFA)

**Estado:** Implemented · **Módulo dueño:** `identity` (la exigencia por empresa, en `sso`) · **Fecha:** 2026-12-20

## 1. Problema

Hoy a omni se entra solo con correo y contraseña, o por SSO (spec 0022). Una contraseña filtrada o repetida en otro sitio basta para leer todas las conversaciones de una empresa, con datos de sus clientes. El MVP promete «MFA TOTP con códigos de respaldo; forzar MFA por tenant» (spec 0000, línea de backlog 0033) y el viaje del administrador lo menciona (`docs/JOURNEYS.md:185`).

Chatwoot lo tiene (`docs/research/chatwoot-mfa.md`), pero su segundo paso es un JWT sin estado que no cuenta intentos, sus códigos de respaldo se consumen sin bloqueo y no avisa a la persona cuando su MFA cambia (§9 de la investigación).

## 2. Objetivos / No objetivos

**Objetivos**
- Que cada persona pueda activar la verificación en dos pasos con una **app autenticadora** (Google Authenticator, Microsoft Authenticator, 1Password, Authy…), escaneando un código QR.
- **10 códigos de respaldo** de un solo uso para cuando no tenga el teléfono.
- Pedir el código después de la contraseña, en un **segundo paso** que se usa una vez, vence a los 5 minutos y termina tras 5 intentos fallidos.
- Que un administrador pueda **exigirlo a toda su empresa**: quien no lo tenga lo configura al entrar, antes de ver nada.
- Que restablecer la contraseña o verificar el correo **nunca** salten el segundo paso.
- Avisar por correo cuando el MFA de alguien se activa, se desactiva, se restablece o se usa un código de respaldo.

**No objetivos** (ver §15)
- Códigos por SMS o por correo como segundo factor (inseguros o caros).
- Llaves de seguridad y passkeys (WebAuthn): spec propia más adelante.
- «Recordar este dispositivo» (pregunta 8).
- MFA para quien entra por SSO: lo exige su proveedor (spec 0022).

## 3. Actores, tenant y permisos

| Acción | admin | supervisor | agente |
|---|---|---|---|
| Activar, desactivar y regenerar sus propios códigos | sí | sí | sí |
| Exigir MFA a la empresa | sí | no | no |
| Ver quién de la empresa tiene MFA activo | sí | no | no |
| Restablecer el MFA de un miembro (pregunta 6) | sí, con límites | no | no |

- El MFA es **de la persona**, no de la empresa: como la contraseña, vale en todas las empresas a las que pertenece. Sus tablas son globales, como `users` y `sessions`, y se leen siempre por `user_id` de la sesión validada.
- La **exigencia** sí es de la empresa (`tenant_auth_settings`, con `tenant_id`), la escribe el módulo `sso` y la lee `identity` por su paquete raíz.
- Activar o desactivar exige una **sesión interactiva** del navegador. Ninguna clave de API ni token de integración puede tocar el MFA.

## 4. Flujos

### Principal: activar
1. En **Perfil > Seguridad**, «Activar verificación en dos pasos». Pide la contraseña actual.
2. El servidor genera un secreto nuevo (20 bytes aleatorios), lo guarda cifrado como **pendiente** y devuelve el QR y la clave en texto para escribirla a mano.
3. La persona escanea el QR y escribe el código de 6 dígitos.
4. Si es correcto: el MFA queda **activo**, se generan 10 códigos de respaldo, se muestran **una sola vez** (copiar, descargar .txt, imprimir), se cierran sus otras sesiones y le llega un correo de aviso.

### Principal: iniciar sesión
1. Correo y contraseña correctos, correo verificado, persona con MFA activo → el servidor **no abre sesión**: crea un **desafío** (token aleatorio, solo su hash guardado, 5 minutos) y responde `200 {"mfa_required": true, "challenge": "…"}`.
2. La pantalla pide el código de 6 dígitos, con el enlace «Usar un código de respaldo».
3. `POST /auth/login/mfa` con el desafío y el código → si es correcto, se borra el desafío y se abre la sesión igual que hoy (cookies, CSRF).
4. Si se usó un código de respaldo: aviso por correo, y si quedan 3 o menos, aviso en la app para regenerarlos.

### Principal: exigir a la empresa
1. En **Ajustes > Seguridad de acceso** (pantalla de la spec 0022), el administrador activa «Exigir verificación en dos pasos». Solo puede si él mismo la tiene activa.
2. La pantalla muestra cuántos miembros aún no la tienen.
3. Desde ese momento, un miembro sin MFA que entra con contraseña, o que ya tenía una sesión abierta en esa empresa, ve **solo** la pantalla de configuración. Ningún otro endpoint de la empresa le responde (`403 mfa_enrollment_required`) hasta que termina.
4. Al entrar con contraseña, el desafío lleva el modo `enroll`: la pantalla muestra el QR, pide el código, muestra los códigos de respaldo y recién entonces abre la sesión.

### Alternativos y de fallo
- **Código incorrecto:** `401 invalid_mfa_code`. Al quinto fallo el desafío se borra y hay que volver a poner la contraseña (`401 mfa_challenge_expired`).
- **Desafío vencido, usado o de otra contraseña:** `401 mfa_challenge_expired`. El desafío guarda una huella del hash de la contraseña: si la contraseña cambia, deja de valer.
- **Código ya usado** (mismo intervalo de 30 s, otra vez): se rechaza como incorrecto.
- **Perdió el teléfono:** entra con un código de respaldo y desactiva o vuelve a configurar el MFA. Sin códigos: pregunta 6.
- **Restablecer la contraseña:** como hoy, no abre sesión; cierra todas y no toca el MFA. El inicio de sesión siguiente pide el código.
- **Verificar el correo:** como hoy, no abre sesión.
- **Desactivar:** pide la contraseña y un código (de la app o de respaldo). Bloqueado con `409 mfa_required_by_tenant` si alguna empresa de la persona lo exige.
- **Regenerar códigos de respaldo:** pide un código de la app; los anteriores dejan de valer.
- **Entra por SSO:** sin segundo paso y fuera de la exigencia (pregunta 4). Si la misma persona entra con contraseña, se le pide.
- **Cambia de empresa** a una que exige MFA sin tenerlo: ve la pantalla de configuración, como en el paso 3 de la exigencia.
- **Relojes desfasados:** se acepta el intervalo anterior y el siguiente (±30 s).

## 5. Reglas de negocio e invariantes

1. Un código de la app vale **una vez**: se guarda el último intervalo usado y solo se acepta uno mayor.
2. Un código de respaldo vale **una vez**, y solo si el MFA está activo.
3. El secreto solo se guarda **cifrado** con el llavero de omni (`credcrypt`, AAD = usuario + propósito `mfa_totp`); nunca va a logs, eventos ni respuestas después de la activación.
4. Los códigos de respaldo y los desafíos se guardan solo como **hash**.
5. Un desafío se usa una vez, vence a los 5 minutos, admite 5 intentos y vale solo mientras la contraseña sea la misma con la que se creó.
6. Nadie abre sesión con contraseña sin el segundo paso si tiene MFA activo, o si su empresa lo exige y no lo tiene (en ese caso, la sesión se abre al terminar de configurarlo).
7. Solo puede activar la exigencia quien tiene MFA activo; desactivarla no tiene condición.
8. Activar, desactivar o restablecer el MFA cierra las demás sesiones de la persona.

## 6. Concurrencia e idempotencia

- **Mismo código de la app en dos pedidos a la vez:** `UPDATE user_mfa SET last_used_step = $paso WHERE user_id = $1 AND last_used_step < $paso RETURNING …`. Solo uno actualiza la fila; el otro recibe «incorrecto».
- **Mismo código de respaldo a la vez:** `UPDATE user_mfa_backup_codes SET used_at = now() WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL RETURNING id`. Solo uno lo consume.
- **Intentos del desafío:** `UPDATE mfa_challenges SET attempts = attempts + 1 WHERE token_hash = $1 AND attempts < 5 AND expires_at > now() RETURNING …`, en la misma transacción que verifica el código; al acertar, `DELETE … RETURNING` lo consume, así dos aciertos simultáneos abren una sola sesión.
- **Activar dos veces:** la fila pendiente se reemplaza con `ON CONFLICT (user_id) DO UPDATE … WHERE enabled_at IS NULL`; activar una fila ya activa es `409 mfa_already_enabled`.
- **Exigir mientras alguien desactiva:** desactivar lee las exigencias de las empresas de la persona con `FOR SHARE` sobre sus filas de `tenant_auth_settings`; activar la exigencia toma `FOR UPDATE` (con `version`). Una de las dos espera.
- Los correos de aviso se encolan con River `InsertTx` en la misma transacción del cambio.

## 7. Contratos

**Perfil (sesión interactiva, CSRF):**
- `GET /me/mfa` → `{enabled, pending, backup_codes_left, required_by: [empresas que lo exigen]}`.
- `POST /me/mfa` `{password}` → `{otpauth_url, secret, qr_svg}`. Errores: `401 invalid_credentials`, `409 mfa_already_enabled`.
- `POST /me/mfa/verify` `{code}` → `{backup_codes: [10]}`. Errores: `401 invalid_mfa_code`, `409 mfa_not_pending`.
- `DELETE /me/mfa` `{password, code | backup_code}` → 204. Errores: `401`, `409 mfa_required_by_tenant`.
- `POST /me/mfa/backup-codes` `{code}` → `{backup_codes: [10]}`.

**Inicio de sesión (público):**
- `POST /auth/login` → igual que hoy, o `200 {mfa_required: true, challenge, mode: "verify" | "enroll"}` sin cookies.
- `POST /auth/login/mfa` `{challenge, code | backup_code}` → la misma respuesta que hoy el inicio de sesión, con cookies.
- `POST /auth/login/mfa/enroll` `{challenge}` → `{otpauth_url, secret, qr_svg}`; luego `POST /auth/login/mfa` con el código completa la configuración, devuelve los códigos de respaldo y abre la sesión.

**Empresa (admin):**
- `tenant_auth_settings` suma `mfa_required` en los endpoints existentes de la spec 0022. Activarlo sin MFA propio: `409 mfa_required_for_admin`.
- `listMembers` suma `mfa_enabled` (solo para admin).

**Guardia:** con la empresa exigiendo MFA, cualquier endpoint de esa empresa responde `403 mfa_enrollment_required` a quien no lo tiene, salvo `getMe`, `/me/mfa*`, `logout`, `listMyTenants` y `setActiveTenant`.

**Límites de frecuencia** (los de `identity`, en Valkey como hoy):
- `mfa_verify_ip`: 10 por minuto por IP (segundo paso y configuración al entrar).
- `mfa_profile_user`: 5 por minuto por persona (verificar, desactivar, regenerar).
- El desafío ya corta a los 5 intentos.

**Eventos de dominio:** `identity.mfa_enabled`, `identity.mfa_disabled`, `identity.mfa_reset`, `identity.mfa_backup_code_used` (solo ids).

## 8. Datos

- `user_mfa` (global, sin `tenant_id`, como `sessions`): `user_id` PK, `secret_ciphertext`, `secret_key_id`, `enabled_at` (nulo = pendiente), `last_used_step bigint`, `created_at`, `updated_at`.
- `user_mfa_backup_codes`: `id`, `user_id`, `code_hash` (SHA-256 con sal por persona), `used_at`, `created_at`; único `(user_id, code_hash)`. Regenerar borra e inserta los 10 en una transacción.
- `mfa_challenges`: `token_hash` PK, `user_id`, `mode` (`verify` | `enroll`), `password_fingerprint` (SHA-256 truncado del `password_hash` vigente de `auth_identities`), `attempts smallint`, `expires_at`, `ip`, `user_agent`. Un job de limpieza borra los vencidos.
- `tenant_auth_settings.mfa_required boolean NOT NULL DEFAULT false`.
- La re-encriptación de credenciales (spec 0023) suma los secretos de MFA.
- Retención: al borrar la persona, todo se borra en cascada; los desafíos viven 5 minutos.

### Referencia Chatwoot y mejoras

| Concepto | Chatwoot (@v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Secreto | `users.otp_secret`, cifrado determinista | `user_mfa` cifrado con `credcrypt` y rotación de claves | Mismo llavero y re-encriptación que las credenciales de canal |
| Repetición de código | `users.consumed_timestep` | `user_mfa.last_used_step`, con `UPDATE … WHERE <` | Correcto también con pedidos simultáneos |
| Códigos de respaldo | lista cifrada en `users.otp_backup_codes`, usado = `XXXXXXXX` | una fila por código, solo hash, `used_at` | Consumo atómico en PostgreSQL |
| Segundo paso | JWT «mfa_login» de 5 minutos, sin estado | desafío en `mfa_challenges`, un uso, 5 intentos, atado a la contraseña | Corta la fuerza bruta por desafío y se invalida al usarse |
| Exigir por cuenta | `accounts.settings.enforce_mfa` | `tenant_auth_settings.mfa_required` | Junto a los otros ajustes de acceso de la spec 0022 |
| Avisos | ninguno | correo al activar, desactivar, restablecer o usar un código de respaldo | La persona se entera si alguien tocó su cuenta |

## 9. UX

- **Perfil > Seguridad** (junto a «Sesiones activas»): estado, botón activar, asistente en tres pasos (QR y clave, código, códigos de respaldo con «Copiar», «Descargar» e «Imprimir» y la casilla «Los guardé»), regenerar y desactivar.
- **Inicio de sesión:** segundo paso con un campo de 6 dígitos (pegar completa todo, `autocomplete="one-time-code"`, envía solo al sexto dígito) y el enlace al código de respaldo. Mensajes claros para vencido y demasiados intentos.
- **Configuración obligatoria:** pantalla completa que explica que la empresa lo exige, con el mismo asistente y «Cerrar sesión».
- **Aviso de pocos códigos:** banner discreto con 3 o menos.
- **Ajustes > Seguridad de acceso:** interruptor «Exigir verificación en dos pasos» con el número de miembros sin configurar; en Miembros, una columna «2 pasos».
- Todo lo nuevo carga de forma diferida (el bundle inicial está en 249,3 KB de 250 KB), salvo el campo del segundo paso, que es parte de la pantalla de inicio de sesión (fuera del panel).
- Textos en español e inglés, sin texto literal en los componentes.

## 10. Observabilidad y auditoría

- Métricas: `identity_mfa_challenges_total{result}` (ok, wrong_code, expired, locked), `identity_mfa_backup_codes_used_total`, `identity_mfa_enrollments_total{source}` (profile, enforced).
- Logs: id de persona y resultado; nunca el código, el secreto, el desafío ni los códigos de respaldo.
- Auditoría: activar, desactivar, restablecer, regenerar códigos y cambiar la exigencia de la empresa.

## 11. Tests

- **Unitarios:** TOTP contra los vectores de prueba del RFC 6238, ventana ±1, formato de códigos de respaldo, comparación de tiempo constante.
- **Integración:** activar, iniciar sesión con código y con código de respaldo, desafío vencido, 5 intentos, contraseña cambiada a mitad, restablecer la contraseña no abre sesión, desactivar bloqueado por la empresa, exigencia con sesión ya abierta, SSO sin segundo paso.
- **Concurrencia:** mismo código de la app y mismo código de respaldo en dos pedidos simultáneos (uno solo entra); dos aciertos sobre un mismo desafío abren una sola sesión.
- **Aislamiento de tenant:** la exigencia de una empresa no bloquea a la persona en otra; un admin no ve el estado de MFA de quien no es miembro de su empresa.
- **E2E:** activar, salir, entrar con el código; empresa que lo exige y miembro que lo configura al entrar.

## 12. Criterios de aceptación

- [x] Dada una persona con MFA activo, cuando pone bien su contraseña, entonces no recibe cookies de sesión hasta poner un código válido.
- [x] Dado un código ya usado, cuando se envía otra vez, entonces se rechaza.
- [x] Dado un desafío con 5 fallos, cuando se envía un código correcto, entonces se rechaza y pide la contraseña otra vez.
- [x] Dado un código de respaldo usado, cuando se vuelve a usar, entonces se rechaza; y la persona recibe un correo de aviso.
- [x] Dada una empresa que exige MFA, cuando un miembro sin MFA entra, entonces solo puede configurarlo o cerrar sesión.
- [x] Dado quien entra por SSO, cuando la empresa exige MFA, entonces entra sin segundo paso.
- [x] Dada una persona en una empresa que lo exige, cuando intenta desactivar su MFA, entonces recibe `409 mfa_required_by_tenant`.

## 13. Rollout

- Sin flag: nadie tiene MFA al desplegar y ninguna empresa lo exige, así que nada cambia hasta que alguien lo active.
- Migración nueva; ninguna fusionada se edita.
- Instalación propia: documentar el comando de la pregunta 6 en `docs/guides/self-hosting`.

## 14. Clarificaciones

- P1–P8 (§15) → R: Diego aprobó las 8 recomendaciones tal como están (2026-12-20): app autenticadora y 10 códigos de respaldo; TOTP en Go sin librería y QR dibujado en el servidor con ADR; la exigencia bloquea al momento y solo la activa un admin con MFA; SSO fuera del segundo paso; desafío en la base de datos; restablecimiento por admin solo para quien no está en otra empresa, más el comando del operador; cerrar las otras sesiones y avisar por correo; «recordar este dispositivo» para después.

## 15. Preguntas abiertas

1. **Método.** ¿App autenticadora (TOTP) más 10 códigos de respaldo, sin SMS ni correo? *Recomiendo que sí*: es lo que hace Chatwoot y lo que promete el MVP; el SMS cuesta dinero y se puede robar, y el correo no protege si la contraseña del correo es la misma. Las passkeys, más adelante en su propia spec.
2. **Código QR y librerías.** ¿Cómo generamos el TOTP y el QR? *Recomiendo* el TOTP escrito en Go con la biblioteca estándar (son unas 40 líneas del RFC 6238, probadas contra sus vectores) y el QR dibujado en el servidor como SVG con una librería Go pequeña, registrada en una ADR. Así el navegador no carga nada nuevo y el bundle no crece.
3. **Exigencia por empresa.** ¿Al activarla, quien ya tiene una sesión abierta queda bloqueado hasta configurarlo (sin cerrarle la sesión), y solo puede activarla un admin que ya tenga MFA? *Recomiendo que sí a las dos*: bloquear al momento evita una ventana en la que la empresa cree estar protegida y no lo está, y pedirle MFA al admin evita que se deje afuera a sí mismo.
4. **Quien entra por SSO.** ¿Queda fuera del segundo paso y de la exigencia? *Recomiendo que sí*: lo pide su proveedor (spec 0022) y pedirlo dos veces molesta sin sumar seguridad. Si esa misma persona entra con contraseña, se le pide.
5. **Segundo paso.** ¿Desafío guardado en la base de datos (un uso, 5 minutos, 5 intentos, atado a la contraseña) en lugar del JWT de Chatwoot? *Recomiendo que sí*: corta la fuerza bruta por desafío y no depende solo del límite por IP.
6. **Perdió el teléfono y los códigos.** ¿Cómo se recupera? *Recomiendo* dos caminos: un admin puede restablecer el MFA de un miembro **solo si esa persona no pertenece a otra empresa** (si no, afectaría cuentas que no administra), y el operador de una instalación propia tiene el comando `omni mfa reset --email …`. Ambos cierran sus sesiones, le avisan por correo y quedan en auditoría. No hay recuperación por correo: anularía el segundo factor.
7. **Sesiones y avisos.** ¿Activar, desactivar o restablecer el MFA cierra las otras sesiones de la persona, y le avisamos por correo de cada cambio y de cada código de respaldo usado? *Recomiendo que sí*: si alguien entró con su contraseña, así lo saca y la persona se entera.
8. **Recordar este dispositivo.** ¿Lo dejamos para después? *Recomiendo que sí*: en Chatwoot es de pago (`enterprise/`), y suma una cookie de larga vida que hay que poder ver y revocar. El código solo se pide al iniciar sesión, no en cada visita.

## 16. Notas de implementación

Decisiones tomadas al implementar, dentro de lo aprobado:

- **Respuesta del login.** Con la contraseña correcta y MFA activo (o exigido por una empresa), `POST /auth/login` responde `202 {challenge, mode}` con `mode` `verify` o `enroll`, sin cookies. `POST /auth/login/mfa` termina el inicio de sesión y `POST /auth/login/mfa/enroll` devuelve el QR cuando hay que configurarlo.
- **Desactivar es un POST.** `POST /me/mfa/disable` en lugar de `DELETE /me/mfa`, porque lleva la contraseña y un código en el cuerpo.
- **Admin por SSO.** Un admin que entró con el proveedor de la empresa también puede exigir MFA (su segundo paso lo pone el proveedor); el resto necesita el suyo propio (`409 mfa_required_for_admin`). La pantalla muestra cuántos miembros todavía no lo tienen.
- **Sin bloqueo entre módulos.** Activar la exigencia y que un miembro desactive su MFA a la vez no se ordenan con un lock común: en ese caso raro el miembro queda sin MFA y el guard lo manda a configurarlo en la siguiente petición, así que la empresa no queda desprotegida.
- **Restablecimiento por admin.** Se comprueba la pertenencia en la transacción de la empresa y el restablecimiento corre en su propia transacción global, porque los avisos por correo son jobs globales que no se pueden encolar dentro de una transacción de empresa.
- **Recifrado.** Los secretos TOTP están cifrados con el keyring de credenciales; el job diario de limpieza de identity los recifra con la clave nueva cuando se rota `SECRETS_ENCRYPTION_KEYS`.
- **Pocos códigos.** El aviso de que quedan 3 códigos de respaldo o menos se muestra en la tarjeta del perfil, no al entrar.

Queda para después:

- «Recordar este dispositivo» (P8).
- Passkeys, en su propia spec.
