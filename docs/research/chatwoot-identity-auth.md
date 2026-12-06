# Chatwoot · login local, confirmación, recuperación, sesiones y perfil

**Fecha:** 2026-12-06 · **Para:** spec 0003 `identity-local-auth` · **Fuente:** copia local de Chatwoot (rama develop, v4.11.2-1416-gc9204f1e84). Solo hechos; las decisiones están en la spec.

## Librerías y módulos
- Devise + `devise_token_auth` sobre el modelo `User` (`app/models/user.rb:59-65`): `database_authenticatable`, `recoverable`, `trackable`, `confirmable`. **No** usa `lockable` (sin bloqueo de cuenta por intentos) ni `timeoutable`.
- Longitud de contraseña 6..128 (`config/initializers/devise.rb:157`). Sin lista de contraseñas comunes.
- `reconfirmable = true` (`devise.rb:136`): cambiar el email deja el nuevo en `unconfirmed_email` hasta confirmarlo.
- `confirm_within` y `allow_unconfirmed_access_for` están comentados (`devise.rb:122,130`): el enlace de confirmación no caduca por defecto.
- `reset_password_within = 6.hours` (`devise.rb:203`). `paranoid` comentado (`devise.rb:78`): por defecto Devise puede revelar si un email existe.

## Sesión
- Token de `devise_token_auth`: `token_lifespan = 2.months`, hasta 25 dispositivos por usuario, sin rotación del token en cada petición (`config/initializers/devise_token_auth.rb:6-18`).
- Los tokens se guardan en la columna JSON `users.tokens` (un campo por usuario con todos los dispositivos).
- El frontend guarda las cabeceras de autenticación en una cookie legible por JavaScript (`cw_d_session_info`, `app/javascript/dashboard/store/utils/api.js:33`) y las reenvía como cabeceras: un XSS puede robar la sesión.
- `remove_tokens_after_password_reset = true` (`devise_token_auth.rb:14`): recuperar la contraseña cierra los demás dispositivos.
- El perfil tiene cambio de contraseña con contraseña actual (`app/controllers/api/v1/profiles_controller.rb:64-78`) y `reset_access_token` para el token de API.

## Rate limit (`config/initializers/rack_attack.rb`)
| Acción | Límite |
|---|---|
| General por IP | `RACK_ATTACK_LIMIT`, 3000/min (`:144`) |
| Login por IP | 5 cada 5 min (`:170`) |
| Login por email | 10 cada 15 min (`:177`) |
| Recuperar contraseña | 5 cada 30 min por IP, 5 por hora por email (`:185-190`) |
| Reenviar confirmación | 5 cada 30 min por IP, 5 por hora por email (`:194-203`) |
| Registro (`POST /api/v1/accounts`) | 5 cada 30 min por IP (`:237`) |

## Registro
- `POST /api/v1/accounts` crea **a la vez** usuario y cuenta (empresa), controlado por `ENABLE_ACCOUNT_SIGNUP` (`app/controllers/api/v1/accounts_controller.rb:28`).

## Datos (`db/schema.rb`, tabla `users`)
`provider`, `uid`, `encrypted_password`, `reset_password_token` (único), `reset_password_sent_at`, `confirmation_token`, `confirmed_at`, `confirmation_sent_at`, `unconfirmed_email`, `name`, `display_name`, `email` (índice **no único**), `tokens` (json), campos de `trackable` (`sign_in_count`, IPs, fechas), `ui_settings` (jsonb), `otp_*` para MFA. Todo en una sola tabla: login local, SAML/OAuth (`provider`, `uid`), MFA y sesiones.

## Qué falla
- Email sin unicidad en BD y sensible a mayúsculas según la ruta (ya anotado en `chatwoot-data-model.md`).
- Sesión expuesta a JavaScript (cookie legible + cabeceras), contraria a ADR-0020.
- Todos los métodos de login y las sesiones mezclados en `users`; añadir un proveedor toca la tabla de usuarios.
- Enlace de confirmación sin caducidad.

## Qué copiamos / qué mejoramos
| Tema | Chatwoot | omni |
|---|---|---|
| Rate limit por acción sensible | Por IP y por email | Se copia el patrón con `platform/ratelimit` (Valkey) |
| Bloqueo de cuenta | No hay | Tampoco: evita que un atacante bloquee a un agente |
| Sesión | Token de 2 meses legible por JS | Sesión de servidor, cookie `HttpOnly` + CSRF, revocable, tabla propia (ADR-0020) |
| Métodos de login | Columnas en `users` | `auth_identities` separada (ADR-0031): `local` hoy, `oidc` en la 0020 |
| Contraseña | bcrypt, mínimo 6 | Argon2id, mínimo y lista de contraseñas comunes |
| Tokens de confirmación y recuperación | Columnas en `users` | Tabla de tokens de un solo uso guardados como hash, con caducidad |
| Registro | Crea usuario y empresa juntos | Crea solo el usuario; la empresa va en la 0004 |
| Recuperar contraseña | Cierra otros dispositivos | Se copia |
