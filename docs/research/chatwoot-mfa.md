# Chatwoot: inicio de sesión en dos pasos (MFA)

> Referencia de comportamiento para la spec 0036. Chatwoot v4.20.3. Solo se lee comportamiento, nunca `enterprise/`. Se cita como `ruta:línea @v4.20.3`.

## 1. Qué guarda

- Todo vive en la tabla `users`: `otp_secret` (cifrado y determinista, con índice único), `otp_required_for_login`, `otp_backup_codes` (cifrado, serializado como lista) y `consumed_timestep` (`db/schema.rb:1848-1855 @v4.20.3`, `app/models/user.rb:81-85 @v4.20.3`).
- `consumed_timestep` guarda el último intervalo de 30 segundos usado, así un código ya usado no sirve otra vez (`app/services/mfa/authentication_service.rb:15-17 @v4.20.3`).
- El MFA es por persona, no por cuenta: vale igual en todas las cuentas a las que pertenece.

## 2. Activarlo

- Es una pantalla del perfil, en tres pasos (`app/controllers/api/v1/profile/mfa_controller.rb:10-24 @v4.20.3`):
  1. **Crear** genera el secreto y devuelve el enlace `otpauth://` (emisor «Chatwoot», etiqueta = correo) para el código QR (`app/services/mfa/management_service.rb:4-7, 23-29 @v4.20.3`).
  2. **Verificar** pide un código de la app; si es correcto, activa el MFA y genera los códigos de respaldo (`management_service.rb:16-21 @v4.20.3`).
  3. La interfaz muestra los códigos para copiarlos o descargarlos (`app/javascript/dashboard/routes/dashboard/settings/profile/MfaSetupWizard.vue @v4.20.3`).
- Los endpoints de MFA exigen una sesión interactiva: un token de API no puede activarlo ni desactivarlo (`mfa_controller.rb:32-36 @v4.20.3`).

## 3. Códigos de respaldo

- **10 códigos** de 8 caracteres hexadecimales en mayúsculas (`management_service.rb:31-32 @v4.20.3`).
- Al usar uno se reemplaza por `XXXXXXXX`; la comparación es de tiempo constante (`management_service.rb:55-70 @v4.20.3`).
- Leer, guardar y reemplazar se hace en Ruby, sin bloqueo: dos pedidos a la vez con el mismo código podrían entrar los dos.
- Regenerarlos exige un código de la app (`mfa_controller.rb:24 @v4.20.3`).
- Si quedan 3 o menos, la interfaz muestra un aviso (`app/javascript/dashboard/components/app/LowBackupCodesBanner.vue @v4.20.3`, `management_service.rb:81-82 @v4.20.3`).

## 4. Iniciar sesión

- Con contraseña correcta y MFA activo, el inicio de sesión no abre sesión: responde **206** con `mfa_required` y un `mfa_token` (`app/controllers/concerns/mfa_authentication_helper.rb:14-19 @v4.20.3`).
- El `mfa_token` es un JWT con propósito «mfa_login» que vence a los **5 minutos** (`app/services/mfa/token_service.rb:4 @v4.20.3`). Es sin estado: no cuenta intentos ni se invalida al usarse.
- El segundo paso vuelve a `/auth/sign_in` con el token y un `otp_code` o un `backup_code` (`app/controllers/devise_overrides/sessions_controller.rb:20-21 @v4.20.3`, `mfa_authentication_helper.rb:53-66 @v4.20.3`).
- **Restablecer la contraseña** y **confirmar el correo** no abren sesión si la persona tiene MFA o lo tiene pendiente; mandan al inicio de sesión (`app/controllers/devise_overrides/passwords_controller.rb:26 @v4.20.3`, `confirmations_controller.rb:17 @v4.20.3`, `mfa_authentication_helper.rb:84-90 @v4.20.3`).

## 5. Desactivarlo

- Pide la contraseña y un código (de la app o de respaldo) (`mfa_controller.rb:7, 66-82 @v4.20.3`).
- Está bloqueado si alguna cuenta de la persona lo exige (`mfa_controller.rb:58-63 @v4.20.3`).

## 6. Exigirlo por cuenta

- La cuenta tiene el ajuste `enforce_mfa` (`app/models/account.rb:63, 175-176 @v4.20.3`), que activa un administrador en Ajustes > Seguridad (`app/javascript/dashboard/routes/dashboard/settings/security/components/EnforceMfa.vue @v4.20.3`).
- Con él activo, quien no tiene MFA recibe «inscripción requerida» en cada pedido a la API de esa cuenta (`app/controllers/concerns/mfa_enforcement_guard.rb:8-25 @v4.20.3`).
- Al iniciar sesión, quien está pendiente recibe un **token de configuración** de 10 minutos atado a una huella de su contraseña: si la contraseña cambia, el token deja de valer (`app/services/mfa/setup_token_service.rb:4, 12-18, 36-39 @v4.20.3`). Con él ve el QR, verifica el código y recién entonces entra (`mfa_authentication_helper.rb:21-51 @v4.20.3`, `app/javascript/dashboard/components/auth/MfaEnforcedSetup.vue @v4.20.3`).
- Quien entra por **SAML** queda fuera de la exigencia (`mfa_enforcement_guard.rb:20-21 @v4.20.3`).

## 7. Límites de frecuencia

(`config/initializers/rack_attack.rb:208-233 @v4.20.3`)

- Verificar, códigos de respaldo y desactivar: 5 por minuto por IP.
- Segundo paso del inicio de sesión: 10 por minuto por IP y 10 por minuto por token.
- Inicio de sesión con token de configuración: 10 por minuto por IP y por token.

## 8. Fuera de alcance

- «Recordar este dispositivo» y otros factores están en `enterprise/`, que no se lee (`app/controllers/concerns/device_verification_guard.rb @v4.20.3` solo muestra que existe el gancho).
- No hay SMS, correo como segundo factor, llaves de seguridad ni passkeys.

## 9. Qué mejorar en omni

1. **El segundo paso en la base de datos, no en un JWT.** Un desafío guardado (solo su hash) se usa una vez, cuenta intentos y se invalida si cambia la contraseña. Así cinco códigos mal puestos terminan el desafío, en lugar de depender solo del límite por IP.
2. **Códigos de respaldo consumidos por PostgreSQL.** Uno por fila, guardado como hash, consumido con un `UPDATE … WHERE used_at IS NULL RETURNING`: dos pedidos a la vez con el mismo código no pueden entrar los dos (regla de concurrencia del repo).
3. **El último intervalo usado también en PostgreSQL**, con `UPDATE … WHERE last_step < $1`, para que el mismo código de la app no sirva dos veces ni en paralelo.
4. **Secreto cifrado con el llavero de omni** (`credcrypt`), con rotación de claves como las credenciales de canal.
5. **Avisos por correo** al activar, desactivar, restablecer o usar un código de respaldo. Chatwoot no avisa.
6. **Cerrar las otras sesiones** al activar o desactivar el MFA.
7. **Quien activa la exigencia debe tener MFA**, como en SSO quien activa «solo SSO» tiene que haber entrado por SSO (spec 0022).
