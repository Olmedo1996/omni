# 0003 · Plan técnico

Spec: [spec.md](spec.md) · ADRs: 0004, 0005, 0006, 0008, 0011, 0016, 0017, 0018, 0020, 0023, 0031, 0032, 0034, 0036 · Fecha: 2026-12-06

## 1. Enfoque

Primero las piezas de plataforma que la spec necesita y que otras specs reutilizarán (config, rate limit por clave, cola de correo, envío SMTP, CSRF). Después el módulo `identity` de dentro hacia fuera: dominio (contraseñas, sesión, tokens) → casos de uso → repositorios sqlc → handlers HTTP y workers. El frontend trabaja desde el principio contra los mocks MSW del contrato. Lo que no pide la spec queda fuera.

Conceptos nuevos (para Diego):
- **Argon2id**: función para guardar contraseñas que a propósito es lenta y usa mucha memoria (19 MiB por cálculo), para que probar millones de contraseñas robadas cueste caro. Por eso limitamos cuántos cálculos hace a la vez cada proceso.
- **HMAC**: "firma" de un texto con una clave secreta. Sin la clave no se puede fabricar una firma válida. Lo usamos para el token CSRF y para que el email no aparezca en claro en las claves de Valkey.
- **CSRF**: ataque en el que otra web hace que tu navegador envíe una petición a omni con tu cookie. Lo frenamos exigiendo una cabecera que solo nuestro JavaScript puede copiar de una cookie de nuestro dominio, y comprobando el `Origin`.
- **Hash de un token**: guardamos `sha256(token)`, no el token. Si alguien roba la base de datos, no tiene enlaces ni sesiones válidas.

## 2. Dependencias nuevas

| Dependencia | Para qué | Cobertura |
|---|---|---|
| `golang.org/x/crypto/argon2` (ya indirecta, pasa a directa) | Hash de contraseñas | ADR-0020/0031 (Argon2id) |
| `github.com/wneessen/go-mail` | Cliente SMTP con STARTTLS/TLS, MIME y multipart | Pequeña, MIT; se justifica en el PR (alternativa: `net/smtp` congelado y sin MIME) |
| Lista de 10.000 contraseñas comunes (SecLists, `Passwords/Common-Credentials/10k-most-common.txt`, licencia MIT) | Política de contraseñas | Archivo embebido con su atribución |
| `github.com/testcontainers/testcontainers-go` con la imagen de Mailpit (`GenericContainer`) | SMTP real en tests de integración | Solo tests |
| `react-hook-form`, `zod`, `@hookform/resolvers` | Formularios del dashboard | Ya exigidos en `web/CLAUDE.md` |

**Verificar al implementar** (no comprobado al escribir el plan): API actual de `go-mail` (`NewClient`, `WithTLSPortPolicy`, `DialAndSendWithContext`); opción `PeriodicJobs` de River y su forma de registrarla en `jobs.Config`; si el modo `strict-server` de oapi-codegen genera cabeceras `Set-Cookie` múltiples (si no, ver §6); API de Mailpit para leer correos en tests (`GET /api/v1/messages`).

## 3. Contrato (T1)

`contracts/openapi/paths/identity.yaml` gana los endpoints de spec §7; `schemas/me.yaml` añade `locale`, `time_zone`, `email_verified`; nuevos `schemas/auth.yaml` (`SignupRequest`, `LoginRequest`, `TokenRequest`, `EmailRequest`, `ResetPasswordRequest`, `UpdateMeRequest`, `ChangePasswordRequest`, `Session`, `SessionList`). Respuestas comunes nuevas en `responses/errors.yaml`: `Unauthorized`, `Forbidden` (para `csrf_failed`), `ValidationFailed`. Los `code` de spec §5/§7 se documentan en la descripción de cada respuesta. `make gen` regenera Go (oapi-codegen strict) y Orval (funciones `fetch` + MSW).

## 4. Datos (T2)

Migración nueva `migrations/<ts>_create_auth_tables.sql` con exactamente el esquema de spec §8 (`ALTER TABLE users ADD COLUMN …`, `auth_identities`, `sessions`, `auth_tokens`). Tablas globales: sin `tenant_id`, sin RLS; `omni_app` recibe permisos por los privilegios por defecto de la 0002. `Down` borra las tablas y columnas.

Consultas sqlc en `db/queries/identity/`:
- `users.sql`: `InsertUserIfAbsent` (`ON CONFLICT (email) DO NOTHING RETURNING`; si no devuelve fila, `GetUserByEmail` en la misma tx), `GetUserByEmail`, `GetUserByID` (con los campos nuevos), `UpdateProfile`, `MarkEmailVerified`, `UpsertDevUser` (amplía la existente: confirmado).
- `identities.sql`: `InsertLocalIdentity`, `GetLocalIdentityByUserID`, `LockLocalIdentity` (`SELECT password_hash … FOR SHARE`, para el login), `UpdatePasswordHash` (pone `password_changed_at`; con variante `… AND password_hash = $old` para el cambio de contraseña), `RehashPassword` (`WHERE user_id = $1 AND password_hash = $old`, **no** toca `password_changed_at`).
- `sessions.sql`: `InsertSession`, `GetActiveSessionByTokenHash` (une con `users`; filtra `revoked_at IS NULL` y las dos caducidades con `$now`), `TouchSession` (`WHERE id = $1 AND last_seen_at < $now - interval '1 minute'`), `RevokeSession` (`WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`), `RevokeUserSessions` (todas o todas menos una), `ListActiveSessions`, `DeleteExpiredSessions`.
- `tokens.sql`: `InvalidateUnusedTokens(user_id, purpose)`, `InsertToken`, `ConsumeToken` (`UPDATE … SET used_at = now() WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $now RETURNING user_id`), `DeleteOldTokens`.

Las caducidades se calculan con `$now` de `platform/clock` (no `now()` de SQL) para poder probarlas.

Los repositorios trabajan sobre `tx.From(ctx)` (la tx del `ctx`), no sobre el pool: T7 migra el `postgres.Users` actual, que hoy recibe el pool.

## 5. Plataforma (T3, T4, T5)

- **`platform/config`** (T3): `APP_PUBLIC_URL` (URL absoluta; en desarrollo `http://localhost:5173`), `AUTH_SECRET` (≥ 32 bytes; en desarrollo una fija y conocida), `SIGNUP_ENABLED` (bool, `false`), `SMTP_*`, `AUTH_HASH_CONCURRENCY` (4), `DEV_USER_PASSWORD`. En producción el proceso no arranca sin `APP_PUBLIC_URL`, `AUTH_SECRET`, `SMTP_HOST` ni `SMTP_FROM` (roles que sirven HTTP o trabajan jobs). Nunca se registran valores secretos.
- **`platform/ratelimit`** (T3): `KeyedLimiter{policy, limit redis_rate.Limit}` con `Allow(ctx, key string)`; la clave en Valkey es `rl:<policy>:<HMAC(RATE_LIMIT_KEY, key)[:32]>`. `IPLimiter` pasa a usarlo por dentro (misma clave que hoy para IPs). `Limit` admite ventanas de minutos/horas (`redis_rate.Limit{Rate, Burst, Period}`). Falla abierta con el contador de la 0002 (`omni.ratelimit.errors`). Sin `VALKEY_URL` (desarrollo y tests unitarios) el limitador es un no-op que deja pasar; en producción `VALKEY_URL` ya es obligatoria (0002). Fuera de producción `RATE_LIMIT_KEY` es aleatoria por arranque: los contadores se reinician al reiniciar, aceptable en desarrollo.
- **`platform/jobs`** (T3): `DefaultQueues()` añade la cola `email` (`MaxWorkers: 5`); campo nuevo `Config.PeriodicJobs` (hoy no existe) que se pasa a `river.Config.PeriodicJobs`; `MaxAttempts` por kind (8 para correos, vía `InsertOpts()` de los args). Los roles `api`/`all` crean un cliente de solo inserción (`Queues` nil) que reciben `bootstrap.Build` e `identity` (signup, reenvío y olvido encolan con `InsertTx`). `bootstrap.Workers` recibe sus dependencias (`cfg`, `pool`, `mail.Sender`, `logger`) para construir `identity` también en el rol `worker`.
- **`platform/mail`** (T4): `Message{To, Subject, Text, HTML}`, interfaz `Sender{Send(ctx, Message) error}`, implementación SMTP con `go-mail` configurada desde `config` y timeout de 10 s; `mailtest` con un `Sender` en memoria para tests unitarios. Nunca registra el cuerpo ni el destinatario: solo el tipo de correo y el resultado.
- **`platform/csrf`** (T5): `Token(secret []byte, sessionID uuid.UUID) string` (HMAC-SHA256, base64url) y middleware `csrf.Protect(secret, allowedOrigin, public func(*http.Request) bool)`: para `POST/PUT/PATCH/DELETE` exige `Origin == APP_PUBLIC_URL` o `Sec-Fetch-Site: same-origin` (si no hay ninguna de las dos, rechaza); si la ruta **no** es pública y hay `Principal` con sesión, exige además `X-CSRF-Token` igual a `Token(secret, sessionID)` con `hmac.Equal`. Las rutas públicas (signup, login, verify, resend, forgot, reset) solo comprueban el origen: así quien tiene una sesión válida pero perdió la cookie CSRF puede volver a entrar. El E2E usa un `APP_PUBLIC_URL` igual al origen de Playwright. Fallo → `httpx.Error{403, "csrf_failed"}`. Va **después** de `auth.Middleware` en el router.
- **`platform/auth`** (T5): `Principal` gana `SessionID uuid.UUID`. `Authenticator.Authenticate` pasa a devolver `(Principal, bool, error)`: con error (PostgreSQL caído) el middleware responde 503 y **no** trata la petición como anónima ni borra cookies. `DevAuthenticator` y `SelectAuthenticator` desaparecen en T7; `Anonymous` solo si queda sin uso.
- **Cabeceras** (T5): `Cache-Control: no-store` en `/api/v1/auth/*` y `/api/v1/me*`; `Referrer-Policy: no-referrer` en todas las respuestas del API y en el `index.html` servido (meta tag, porque en desarrollo lo sirve Vite).

`platform` sigue sin importar `internal/modules/**` (depguard).

## 6. Módulo identity · backend (T6–T10)

```text
internal/modules/identity/
  identity.go          API pública: Module, SessionAuthenticator (implementa auth.Authenticator), Workers(), PeriodicJobs()
  module.go            cableado
  domain/              user.go (+Locale, TimeZone, EmailVerified), password.go (política + lista embebida), session.go (caducidad), token.go (propósitos, TTL), errors.go
  app/                 ports.go, signup.go, verify_email.go, resend_verification.go, login.go, logout.go, authenticate.go,
                       forgot_password.go, reset_password.go, update_profile.go, change_password.go, sessions.go, send_email.go, cleanup.go, ensure_dev_user.go
  adapters/postgres/   repos sqlc (users, identities, sessions, tokens)
  adapters/crypto/     argon2id.go (Hasher con semáforo y PHC), random.go (tokens)
  adapters/http/       handler.go (strict), cookies.go, mapping de errores de dominio → httpx.Error
  adapters/jobs/       workers de River: send_verification_email, send_password_reset, send_account_exists, send_finish_signup, cleanup_auth
  adapters/mail/       plantillas text/html embebidas (es, en) y su render
```

Puertos de `app/` (interfaces): `Users`, `Identities`, `Sessions`, `Tokens`, `Hasher`, `Mailer` (envía un tipo de correo con un enlace), `RateLimiter` (`Allow(ctx, policy, key)`), `Enqueuer` (encola un job dentro de la transacción del `ctx`), `TxRunner` (`WithoutTenant`), `Clock`, `IDs`, `RandomTokens`.

**Flujo de transacciones** (todas `tx.WithoutTenant` con `reason` fijo, p. ej. `"identity.signup"`):
- **Signup:** validar (fuera de tx) → hash (fuera de tx, con semáforo) → tx { `InsertUserIfAbsent`; si nuevo: `InsertLocalIdentity` + encolar verificación; si existe: según `email_verified_at`, encolar verificación o "ya tienes cuenta" } → 202.
- **Login:** rate limit (email + IP) → leer usuario e identidad (incluido `password_changed_at`) → verificar hash (fuera de tx; con hash ficticio precalculado si no existe) → tx { `LockLocalIdentity` (`FOR SHARE`); si el hash cambió respecto al leído → se repite el login una vez desde la lectura (normalmente otro login simultáneo hizo el rehash; tras un reset la contraseña antigua falla esa segunda comprobación y da `invalid_credentials`) (se compara el hash y no `password_changed_at`: cada hash nuevo lleva sal nueva, y dos cambios en el mismo instante tendrían la misma fecha; lo detectó el test de carrera de T11); `InsertSession` } → si `NeedsRehash`, `RehashPassword` condicionado al hash leído en **su propia** tx (dentro de la del `FOR SHARE`, dos logins simultáneos se bloqueaban mutuamente: lo encontró la revisión) → cookies. El `FOR SHARE` espera a un reset en curso (que tiene la fila bloqueada por su `UPDATE`) y, tras su commit, ve el cambio: una sesión creada con la contraseña antigua nunca sobrevive a un reset (§6 de la spec).
- **Reset:** validar → hash → tx { `ConsumeToken`; `UpdatePasswordHash` (primero: toma el lock de la fila de la identidad); `MarkEmailVerified`; `RevokeUserSessions(all)`; `InvalidateUnusedTokens(password_reset)` }. Si `ConsumeToken` no devuelve fila → `invalid_token` y rollback.
- **Change password:** rate limit por usuario → verificar actual (fuera de tx) → hash → tx { `UpdatePasswordHash … AND password_hash = $leído` (0 filas → un reset ganó: `invalid_credentials`); `RevokeUserSessions(except current)` }.
- **Verify email:** tx { `ConsumeToken(email_verification)`; `MarkEmailVerified` }.
- **Workers de correo:** tx { `InvalidateUnusedTokens`; `InsertToken` } → commit → `Mailer.Send` fuera de la tx. El job usa `UniqueOpts{ByArgs: true}` con los estados por defecto de River (incluyen `available`, `pending`, `running`, `scheduled`, `retryable`) y solo `user_id` marcado con la etiqueta `river:"unique"`: la unicidad es por `(kind, user_id)` aunque cambie el `locale` (args `{user_id, locale}` sin tenant: son jobs globales, permitido por la 0002). Verificar contra River v0.51.
- **Authenticate (cada petición):** una tx corta `WithoutTenant("identity.authenticate")` { `GetActiveSessionByTokenHash` (una consulta indexada) → `TouchSession` condicional } → `Principal{UserID, SessionID}`. Error de BD → error (503), no anónimo. Si la cookie existe pero la sesión no vale, un middleware de `identity` montado en bootstrap (`identity.ClearInvalidSessionCookies`) añade el borrado de cookies a la respuesta: así `platform` no conoce los nombres de cookie y el borrado vale para el 401 de cualquier módulo.

**Cookies desde el handler strict:** en modo strict cada respuesta es una interfaz con un método `Visit<Op>Response(w http.ResponseWriter) error`; el handler devuelve tipos propios de `adapters/http/cookies.go` que implementan ese método y escriben varios `Set-Cookie` antes del cuerpo. Sin jar ni middleware.

**Tiempo equivalente sin usuario:** al arrancar se calcula una vez un hash Argon2id de una contraseña aleatoria; el login de un email inexistente verifica contra él.

**Logs de seguridad:** un helper `securityLog(ctx, event, attrs…)` que solo acepta `user_id`, `session_id`, `result` y el HMAC de la IP; test que captura el handler de `slog` y busca el email y la contraseña.

**Usuario de desarrollo (T7):** `EnsureDevUser` pasa a crear o completar `dev@omni.local` confirmado con identidad local; solo calcula y guarda un hash nuevo si el guardado no verifica `DEV_USER_PASSWORD` (evita 19 MiB de Argon2 en cada arranque). Se llama desde `bootstrap.Build` solo en desarrollo. `bootstrap.SelectAuthenticator` desaparece: siempre `identity.SessionAuthenticator`.

**Limpieza (T10):** `cleanup_auth` diario (periodic job de River) ejecuta `DeleteExpiredSessions` y `DeleteOldTokens` con `$now`.

## 7. Frontend (T12–T14)

Módulo `web/apps/dashboard/src/modules/identity` (ADR-0036):
- `domain/`: `User` (+`locale`, `timeZone`, `emailVerified`), `Session`, `password-policy.ts` (longitud mínima, solo ayuda visual), errores de dominio (`InvalidCredentials`, `EmailNotVerified`, `RateLimited{retryAfterSeconds}`, `InvalidToken`, `SignupDisabled`, `ValidationError{fields}`).
- `ports/identity-api-port.ts`: un método por endpoint de spec §7.
- `adapters/http-identity-api-adapter.ts`: usa las funciones generadas; traduce status + `code` del problem+json a errores de dominio.
- `application/use-cases/`: `login`, `logout`, `signup`, `verify-email`, `resend-verification`, `forgot-password`, `reset-password`, `update-profile`, `change-password`, `list-sessions`, `revoke-session`, `revoke-other-sessions`, `get-current-user`.
- `presentation/`: `routes.ts` con rutas públicas (`/login`, `/signup`, `/verify-email`, `/forgot-password`, `/reset-password`) y protegidas (`/`, `/settings/profile`) bajo una ruta de layout sin path con `beforeLoad` (guardia); `pages/`, `components/` (formularios solo con props), `hooks/queries|mutations|forms/` (Zod + React Hook Form).
- **CSRF y credenciales en un solo sitio:** Orval `override.mutator` apunta a `web/packages/api-client/custom-fetch.ts` (escrito a mano y **fuera** de `src/`, que Orval limpia con `clean: true`; se actualiza la descripción del `package.json` del paquete y la regla de `web/CLAUDE.md` para documentar esta única excepción), que añade `credentials: 'same-origin'` y, en métodos que cambian datos, `X-CSRF-Token` leída de la cookie `__Host-omni_csrf`/`omni_csrf`.
- **401 a mitad de uso:** `app/query-client.ts` registra `QueryCache`/`MutationCache` `onError`; si el error es `Unauthenticated` (lo lanza el adaptador en endpoints protegidos), limpia la caché y navega a `/login?expired=1` con el router del contexto.
- **Token en la URL:** la página de verificación y la de reset leen `token` con `validateSearch` (Zod), lo envían y hacen `navigate({ search: {}, replace: true })`.
- Textos en español fijo (la 0006 trae i18n). Sin `packages/ui` todavía: HTML semántico y CSS mínimo.

## 8. Concurrencia y riesgos

| Riesgo | Mitigación | Test |
|---|---|---|
| Registro duplicado | `UNIQUE(email)` + `ON CONFLICT DO NOTHING` | Concurrencia 20× (T11) |
| Doble uso de token | `UPDATE … WHERE used_at IS NULL … RETURNING` | Concurrencia 10× (T11) |
| Sesión creada durante un reset | Sesión se inserta tras leer el hash; reset revoca por `user_id` en su tx | Test de carrera reset vs login (T11) |
| Memoria por Argon2id | Semáforo por proceso + espera máx. 5 s → 503 | Unitario del semáforo (T6) |
| Escrituras por petición | `TouchSession` condicional (1 min) | Integración (T7) |
| Enumeración por tiempo | Hash ficticio | Test con tolerancia (T11) |
| Red dentro de tx | Workers: tx de tokens, commit, luego SMTP | Revisión + test con `Sender` que falla (T8) |
| PII en logs | Helper de logs de seguridad | Test de logs (T11) |

## 9. Plan de tests

Unitarios por tarea; integración con Testcontainers (PostgreSQL, Valkey, Mailpit) en `make test-int`; concurrencia con `/concurrency-test` (T11); frontend con Vitest + MSW por tarea; E2E Playwright en T15 (registro → Mailpit → confirmar → login → perfil → sesiones → logout; olvido → reset → login; el E2E de la 0001 inicia sesión con el usuario de desarrollo).

## 10. Revisión de arquitectura

Revisión propia al escribir el plan (límites, tenancy con tablas globales y `WithoutTenant`, sin red en transacciones) y revisión del subagente `architect` al empezar la implementación (2026-12-06): **OK con cambios**, sin contradicción con ADR Accepted ni ADR nueva. Correcciones incorporadas arriba:
- Bloqueantes: login con `FOR SHARE` sobre la identidad y comprobación del hash leído (un reset concurrente ya no deja viva una sesión con la contraseña antigua); `RehashPassword` y cambio de contraseña condicionados al hash leído; unicidad de River con estados por defecto y solo `user_id` como clave; cliente de jobs de solo inserción en `api` y `Workers` con dependencias; `Authenticate` devuelve error → 503; cookies con tipos de respuesta strict propios en lugar de jar, y borrado de cookies inválidas con un middleware de `identity`.
- Recomendables: nombre real de la métrica de fail-open; limitador no-op sin Valkey; tx corta en `Authenticate`; texto de spec §6 sobre registros simultáneos; `GetUserByEmail` tras el conflicto y tx de verify-email; CSRF solo de origen en rutas públicas; `custom-fetch.ts` fuera de `src/`; `EnsureDevUser` sin rehash innecesario y llamado desde `Build`; repos sobre `tx.From(ctx)`.
