# 0046 · Recordar el dispositivo y passkeys

**Estado:** Approved · **Módulo dueño:** `identity` (la exigencia por empresa sigue en `sso`) · **Fecha:** 2026-12-24

## 1. Problema
Con la verificación en dos pasos (spec 0036) quien entra todos los días desde la misma computadora escribe el código cada vez. Y la única forma de entrar sin contraseña es el SSO de la empresa: una persona o una empresa pequeña sin proveedor de identidad depende de una contraseña que se puede filtrar. Chatwoot no ofrece ninguna de las dos cosas en su edición libre ([investigación](../../docs/research/chatwoot-trusted-devices-and-passkeys.md)). La spec 0036 dejó las dos para después (§2 y pregunta 8).

## 2. Objetivos / No objetivos
### Objetivos
- **Recordar este dispositivo** durante 30 días al pasar el segundo paso: en ese navegador, con la contraseña alcanza.
- Ver y olvidar los dispositivos recordados en **Perfil > Seguridad**, y olvidarlos todos ante un cambio de seguridad.
- **Passkeys** (WebAuthn): agregarlas en el perfil, entrar con una sin escribir correo ni contraseña, y usarlas como segundo paso en lugar del código.
- Que una passkey cuente como verificación en dos pasos para la exigencia de la empresa.

### No objetivos
- Llaves de seguridad sin verificación del usuario (sin PIN ni huella): se rechazan, porque no cuentan como dos pasos.
- Atestación del fabricante o listas de modelos permitidos: se pide `none`.
- Passkeys para el visitante del widget o para claves de API.
- Recordar el dispositivo para quien entra por SSO: lo decide su proveedor (spec 0022).

## 3. Actores, tenant y permisos
| Acción | admin | supervisor | agente |
|---|---|---|---|
| Recordar su dispositivo, ver y olvidar los suyos | sí | sí | sí |
| Agregar, renombrar y borrar sus passkeys | sí | sí | sí |
| Restablecer el MFA de un miembro (también borra sus passkeys y dispositivos) | sí, con los límites de 0036 | no | no |

- Como el MFA, los dispositivos y las passkeys son **de la persona**: tablas globales por `user_id`, sin `tenant_id`, leídas siempre con el usuario de la sesión validada o del desafío.
- Todo cambio exige una **sesión interactiva** del navegador: ninguna clave de API (spec 0043) toca dispositivos ni passkeys.

## 4. Flujos
### Recordar el dispositivo
1. En el segundo paso (código de la app, código de respaldo o passkey), la casilla **Recordar este dispositivo durante 30 días** viene sin marcar.
2. Si está marcada y el paso es correcto: se crea un dispositivo con un secreto aleatorio de 32 bytes (se guarda solo su hash), un nombre legible sacado del navegador («Chrome en macOS») y vence a los 30 días. El navegador recibe la cookie `__Host-omni_device` (en desarrollo `omni_device`), HttpOnly, Secure, SameSite=Lax, con la misma duración.
3. En el próximo inicio con contraseña, si la persona tiene MFA activo y la cookie corresponde a un dispositivo suyo vigente, se abre la sesión sin desafío y se anota el uso. El vencimiento no se corre: a los 30 días se vuelve a pedir el código.
4. Una cookie de otra persona, vencida u olvidada no hace nada: se pide el código como siempre y se borra la cookie.

### Olvidar
- **Perfil > Seguridad > Dispositivos recordados** lista nombre, cuándo se recordó y el último uso, con «Este dispositivo» marcado. **Olvidar** en cada uno y **Olvidar todos**.
- Se olvidan todos solos al: cambiar o restablecer la contraseña, desactivar el MFA, restablecerlo un admin o el operador, y **Cerrar las demás sesiones** (salvo el dispositivo actual).
- Hasta 10 por persona: al recordar el undécimo se olvida el de uso más viejo.

### Agregar una passkey
1. **Perfil > Seguridad > Passkeys > Agregar passkey** pide la contraseña actual (quien solo entra con passkey confirma con una passkey suya).
2. El navegador crea la credencial con: clave descubrible obligatoria, verificación del usuario obligatoria, atestación `none`, algoritmos ES256 y RS256, excluyendo las que ya tiene.
3. Se guarda con el nombre «Passkey» y la fecha; se puede renombrar (hasta 60 caracteres).
4. Le llega un correo de aviso, como en los cambios de MFA de 0036.

### Entrar con una passkey
1. En la pantalla de inicio, **Entrar con una passkey** pide al navegador una credencial de este sitio sin indicar usuario.
2. El servidor verifica firma, origen, `rpId`, verificación del usuario y el contador; busca la passkey por su id y abre la sesión de su dueño sin pedir código.
3. Aplican las mismas reglas que la contraseña: correo verificado, persona activa, límite de intentos por IP, y las empresas que apagaron el inicio con contraseña (spec 0022) no se abren con passkey.

### Passkey como segundo paso
- En la pantalla del código, **Usar una passkey** pide una credencial de esa persona (lista de permitidas del desafío). Correcta: termina el desafío como un código válido.

### Borrar una passkey
- Pide la contraseña o una passkey. Si la empresa exige dos pasos y esa es su última forma (no tiene app autenticadora ni otra passkey), se rechaza: `409 last_factor`.

## 5. Reglas de negocio e invariantes
- Una passkey sin verificación del usuario (`UV`) se rechaza al agregarla y al entrar.
- La exigencia de dos pasos de la empresa (0036) se cumple con la app autenticadora **o** con al menos una passkey.
- Si el contador de firmas baja o no sube cuando antes era mayor que 0, se rechaza el inicio (posible clon), se registra y se avisa por correo. Contador 0 siempre (passkeys sincronizadas) es válido.
- Un dispositivo recordado nunca salta la **activación forzada** del MFA: si la persona aún no tiene MFA, no hay segundo paso que saltar.
- El restablecimiento de MFA por un admin o el operador borra la app, los códigos, las passkeys y los dispositivos.
- `rpId` es el dominio público de omni (`DOMAIN`); el origen permitido es el del panel (`PUBLIC_BASE_URL`). Cambiar el dominio invalida las passkeys existentes: el operador lo ve en la guía.

## 6. Concurrencia e idempotencia
- Los desafíos de WebAuthn son de un solo uso, viven 5 minutos y se consumen con `DELETE … RETURNING`.
- La actualización del contador va con `WHERE sign_count = $anterior`: dos inicios con la misma firma no pasan los dos.
- El límite de 10 dispositivos se aplica en la misma transacción que crea el nuevo, bloqueando la fila del usuario.

## 7. Contratos
- `POST /auth/login/mfa` suma `remember_device` (booleano) y acepta `passkey` (respuesta del navegador) en lugar de `code`.
- `POST /auth/passkey/options` y `POST /auth/passkey` (entrar con passkey).
- `GET /api/v1/profile/devices`, `DELETE /api/v1/profile/devices/{id}`, `DELETE /api/v1/profile/devices`.
- `GET /api/v1/profile/passkeys`, `POST /api/v1/profile/passkeys/options`, `POST /api/v1/profile/passkeys`, `PATCH|DELETE /api/v1/profile/passkeys/{id}`.
- Errores nuevos: `passkey_invalid` (401), `passkey_not_allowed` (403, empresa sin contraseña), `last_factor` (409), `user_verification_required` (422).

## 8. Datos
- `trusted_devices`: `id`, `user_id`, `token_hash` (único), `label`, `created_at`, `last_used_at`, `expires_at`. Índice por usuario. Purga diaria de vencidos.
- `user_passkeys`: `id`, `user_id`, `credential_id` (único), `public_key`, `sign_count`, `aaguid`, `transports`, `backup_eligible`, `backup_state`, `name`, `created_at`, `last_used_at`.
- `webauthn_challenges`: `id`, `user_id` (nulo para entrar sin usuario), `purpose` (`register`, `login`, `second_step`), `challenge` y datos de sesión, `expires_at`.
- Librería: `github.com/go-webauthn/webauthn`, con su ADR.

## 9. UX
- Casilla en el segundo paso; sección **Dispositivos recordados** y sección **Passkeys** en Perfil > Seguridad.
- Botón **Entrar con una passkey** en la pantalla de inicio, solo si el navegador las soporta.
- Textos que dicen qué hace cada acción: «Quien use esta computadora entra solo con tu contraseña durante 30 días».

## 10. Observabilidad y auditoría
- Registro de seguridad (0036): dispositivo recordado, olvidado, passkey agregada, borrada, usada, rechazada por contador. Sin secretos ni ids de credencial completos.
- Métricas de inicios por método: contraseña, contraseña con dispositivo recordado, passkey.

## 11. Tests
- Integración: recordar y saltar el código; cookie de otro usuario, vencida u olvidada; olvidar al cambiar la contraseña, al desactivar MFA y al cerrar las demás sesiones; límite de 10.
- Passkeys con un autenticador virtual en Go: agregar, entrar, segundo paso, contador, UV ausente, empresa sin contraseña, último factor.
- Aislamiento: los endpoints de perfil nunca ven dispositivos ni passkeys de otra persona.
- E2E: recordar el dispositivo; la passkey con el autenticador virtual de Chromium.

## 12. Criterios de aceptación
- Con MFA activo, marcar la casilla y volver a entrar en el mismo navegador no pide código; en otro navegador sí.
- Cambiar la contraseña hace que el próximo inicio pida el código.
- Entrar con una passkey abre la sesión sin correo ni contraseña, y con la exigencia de la empresa activa no pide configurar la app.

## 13. Rollout
- Dos PR: el primero, dispositivos recordados; el segundo, passkeys con su ADR. Migraciones nuevas, compatibles hacia atrás. Sin flag: la casilla y las secciones aparecen solas.

## 14. Clarificaciones
Ninguna pendiente.

## 15. Decisiones (aprobadas por la regla de avanzar sola, 2026-12-24)
1. 30 días fijos, sin correrse con el uso: es lo habitual y obliga a un código al mes como mínimo.
2. La casilla viene sin marcar: en una computadora compartida, recordar debe ser una decisión.
3. Se olvidan todos los dispositivos ante cualquier cambio de seguridad, como hace 0036 con las sesiones.
4. Passkeys descubribles con verificación del usuario obligatoria, para que cuenten como dos pasos y se pueda entrar sin correo.
5. La passkey cumple la exigencia de la empresa: es más fuerte que el código de la app.
6. Las empresas sin inicio con contraseña tampoco aceptan passkeys: la passkey reemplaza a la contraseña, no al SSO.

## 16. Notas de implementación (primer PR: dispositivos recordados)
- La cookie solo se lee en las rutas de identidad (`RequestInfo`), y nunca sale en una respuesta: el servidor guarda su hash.
- Una cookie que ya no sirve (vencida, olvidada o de otra persona) se borra en la respuesta del inicio que pide el código.
- La lista del perfil se pide solo con la verificación activa, y la sección no aparece si está vacía.
- `MFA.Delete` (desactivar o restablecer) borra también los dispositivos; cambiar o restablecer la contraseña, el reclamo de una cuenta por SSO o por invitación, también.
- Endpoints: `GET|DELETE /api/v1/me/devices` y `DELETE /api/v1/me/devices/{id}`; `remember_device` en `POST /api/v1/auth/login/mfa`.

### Segundo PR: passkeys
- `rpId` es el host de `APP_PUBLIC_URL` y el único origen el del panel (no `DOMAIN` ni `PUBLIC_BASE_URL`, que es el de los webhooks). Sin `APP_PUBLIC_URL` las passkeys responden 503 `passkeys_unavailable`.
- Rutas, en línea con las de dispositivos: `GET|POST /api/v1/me/passkeys`, `POST /api/v1/me/passkeys/options`, `PATCH /api/v1/me/passkeys/{id}`, y borrar con `POST /api/v1/me/passkeys/{id}/remove` (lleva la contraseña en el cuerpo). Entrar: `POST /api/v1/auth/passkey/options` (con `challenge` para el segundo paso) y `POST /api/v1/auth/passkey`; el segundo paso es `passkey` en `POST /api/v1/auth/login/mfa`.
- Agregar y borrar piden la contraseña; quien no tiene contraseña (solo SSO) no agrega passkeys, lo que coincide con la decisión 6.
- Una sesión abierta con passkey es `local`: la guarda del SSO de 0022 ya la rechaza en las empresas sin inicio con contraseña.
- Con una passkey, la contraseña sola abre el segundo paso (`has_app` y `has_passkey` en la respuesta 202), y desactivar la app está permitido aunque la empresa exija dos pasos.
- La credencial completa de la librería se guarda en `user_passkeys.record` (ADR-0050); el contador que vale es la columna, y se actualiza con `WHERE sign_count = $anterior`.
- Correos nuevos: `passkey_added` y `passkey_rejected` (contador que bajó).
- Las pruebas usan un autenticador por software (`adapters/webauthn/webauthntest`) y el E2E el autenticador virtual de Chromium.

