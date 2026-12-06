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
- `users.sql`: `InsertUserIfAbsent` (`ON CONFLICT (email) DO NOTHING RETURNING`), `GetUserByEmail`, `GetUserByID` (con los campos nuevos), `UpdateProfile`, `MarkEmailVerified`, `UpsertDevUser` (amplía la existente: confirmado).
- `identities.sql`: `InsertLocalIdentity`, `GetLocalIdentityByUserID`, `UpdatePasswordHash` (pone `password_changed_at`).
- `sessions.sql`: `InsertSession`, `GetActiveSessionByTokenHash` (une con `users`; filtra `revoked_at IS NULL` y las dos caducidades con `$now`), `TouchSession` (`WHERE id = $1 AND last_seen_at < $now - interval '1 minute'`), `RevokeSession` (`WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`), `RevokeUserSessions` (todas o todas menos una), `ListActiveSessions`, `DeleteExpiredSessions`.
- `tokens.sql`: `InvalidateUnusedTokens(user_id, purpose)`, `InsertToken`, `ConsumeToken` (`UPDATE … SET used_at = now() WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $now RETURNING user_id`), `DeleteOldTokens`.

Las caducidades se calculan con `$now` de `platform/clock` (no `now()` de SQL) para poder probarlas.

## 5. Plataforma (T3, T4, T5)

- **`platform/config`** (T3): `APP_PUBLIC_URL` (URL absoluta; en desarrollo `http://localhost:5173`), `AUTH_SECRET` (≥ 32 bytes; en desarrollo una fija y conocida), `SIGNUP_ENABLED` (bool, `false`), `SMTP_*`, `AUTH_HASH_CONCURRENCY` (4), `DEV_USER_PASSWORD`. En producción el proceso no arranca sin `APP_PUBLIC_URL`, `AUTH_SECRET`, `SMTP_HOST` ni `SMTP_FROM` (roles que sirven HTTP o trabajan jobs). Nunca se registran valores secretos.
- **`platform/ratelimit`** (T3): `KeyedLimiter{policy, limit redis_rate.Limit}` con `Allow(ctx, key string)`; la clave en Valkey es `rl:<policy>:<HMAC(RATE_LIMIT_KEY, key)[:32]>`. `IPLimiter` pasa a usarlo por dentro (misma clave que hoy para IPs). `Limit` admite ventanas de minutos/horas (`redis_rate.Limit{Rate, Burst, Period}`). Falla abierta con el contador de la 0002.
- **`platform/jobs`** (T3): `DefaultQueues()` añade la cola `email` (`MaxWorkers: 5`); `Config.PeriodicJobs` para jobs periódicos; `MaxAttempts` por kind (8 para correos).
- **`platform/mail`** (T4): `Message{To, Subject, Text, HTML}`, interfaz `Sender{Send(ctx, Message) error}`, implementación SMTP con `go-mail` configurada desde `config` y timeout de 10 s; `mailtest` con un `Sender` en memoria para tests unitarios. Nunca registra el cuerpo ni el destinatario: solo el tipo de correo y el resultado.
- **`platform/csrf`** (T5): `Token(secret []byte, sessionID uuid.UUID) string` (HMAC-SHA256, base64url) y middleware `csrf.Protect(secret, allowedOrigin)`: para `POST/PUT/PATCH/DELETE` exige `Origin == APP_PUBLIC_URL` o `Sec-Fetch-Site: same-origin` (si no hay ninguna de las dos, rechaza); si hay `Principal` con sesión, exige `X-CSRF-Token` igual a `Token(secret, sessionID)` con `hmac.Equal`. Fallo → `httpx.Error{403, "csrf_failed"}`. Va **después** de `auth.Middleware` en el router.
- **`platform/auth`** (T5): `Principal` gana `SessionID uuid.UUID`. `DevAuthenticator` y la rama de desarrollo de `SelectAuthenticator` desaparecen en T7.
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
  adapters/jobs/       workers de River: send_verification_email, send_password_reset, send_account_exists, cleanup_auth
  adapters/mail/       plantillas text/html embebidas (es, en) y su render
```

Puertos de `app/` (interfaces): `Users`, `Identities`, `Sessions`, `Tokens`, `Hasher`, `Mailer` (envía un tipo de correo con un enlace), `RateLimiter` (`Allow(ctx, policy, key)`), `Enqueuer` (encola un job dentro de la transacción del `ctx`), `TxRunner` (`WithoutTenant`), `Clock`, `IDs`, `RandomTokens`.

**Flujo de transacciones** (todas `tx.WithoutTenant` con `reason` fijo, p. ej. `"identity.signup"`):
- **Signup:** validar (fuera de tx) → hash (fuera de tx, con semáforo) → tx { `InsertUserIfAbsent`; si nuevo: `InsertLocalIdentity` + encolar verificación; si existe: según `email_verified_at`, encolar verificación o "ya tienes cuenta" } → 202.
- **Login:** rate limit (email + IP) → leer usuario e identidad → verificar hash (fuera de tx; con hash ficticio precalculado si no existe) → si `NeedsRehash`, `UpdatePasswordHash` → `InsertSession` → cookies. La sesión se inserta **después** de leer el hash: si un reset concurrente revoca sesiones después, la revoca también (§6 de la spec).
- **Reset:** validar → hash → tx { `ConsumeToken`; `UpdatePasswordHash`; `MarkEmailVerified`; `RevokeUserSessions(all)`; `InvalidateUnusedTokens(password_reset)` }. Si `ConsumeToken` no devuelve fila → `invalid_token` y rollback.
- **Change password:** rate limit por usuario → verificar actual → hash → tx { `UpdatePasswordHash`; `RevokeUserSessions(except current)` }.
- **Workers de correo:** tx { `InvalidateUnusedTokens`; `InsertToken` } → commit → `Mailer.Send` fuera de la tx. El job usa `river.JobArgs` con `UniqueOpts{ByArgs: true, ByState: pending}` (args `{user_id, locale}` sin tenant: son jobs globales, permitido por la 0002).
- **Authenticate (cada petición):** `GetActiveSessionByTokenHash` (una consulta indexada) → `TouchSession` condicional → `Principal{UserID, SessionID}`. Sin transacción explícita (lecturas sueltas con `WithoutTenant`). Si la cookie existe pero la sesión no vale, el handler de 401 borra las cookies.

**Cookies desde el handler strict:** un middleware del módulo guarda en el `ctx` un `cookieJar` que el handler rellena (`SetSession`, `Clear`) y que se vuelca en la respuesta antes de escribir la cabecera. Así no dependemos de que oapi-codegen soporte varios `Set-Cookie` (verificar; si lo soporta, se usa el contrato y se quita el jar).

**Tiempo equivalente sin usuario:** al arrancar se calcula una vez un hash Argon2id de una contraseña aleatoria; el login de un email inexistente verifica contra él.

**Logs de seguridad:** un helper `securityLog(ctx, event, attrs…)` que solo acepta `user_id`, `session_id`, `result` y el HMAC de la IP; test que captura el handler de `slog` y busca el email y la contraseña.

**Usuario de desarrollo (T7):** `EnsureDevUser` pasa a crear o completar `dev@omni.local` confirmado con identidad local y hash de `DEV_USER_PASSWORD`. `bootstrap.SelectAuthenticator` desaparece: siempre `identity.SessionAuthenticator`.

**Limpieza (T10):** `cleanup_auth` diario (periodic job de River) ejecuta `DeleteExpiredSessions` y `DeleteOldTokens` con `$now`.

## 7. Frontend (T12–T14)

Módulo `web/apps/dashboard/src/modules/identity` (ADR-0036):
- `domain/`: `User` (+`locale`, `timeZone`, `emailVerified`), `Session`, `password-policy.ts` (longitud mínima, solo ayuda visual), errores de dominio (`InvalidCredentials`, `EmailNotVerified`, `RateLimited{retryAfterSeconds}`, `InvalidToken`, `SignupDisabled`, `ValidationError{fields}`).
- `ports/identity-api-port.ts`: un método por endpoint de spec §7.
- `adapters/http-identity-api-adapter.ts`: usa las funciones generadas; traduce status + `code` del problem+json a errores de dominio.
- `application/use-cases/`: `login`, `logout`, `signup`, `verify-email`, `resend-verification`, `forgot-password`, `reset-password`, `update-profile`, `change-password`, `list-sessions`, `revoke-session`, `revoke-other-sessions`, `get-current-user`.
- `presentation/`: `routes.ts` con rutas públicas (`/login`, `/signup`, `/verify-email`, `/forgot-password`, `/reset-password`) y protegidas (`/`, `/settings/profile`) bajo una ruta de layout sin path con `beforeLoad` (guardia); `pages/`, `components/` (formularios solo con props), `hooks/queries|mutations|forms/` (Zod + React Hook Form).
- **CSRF y credenciales en un solo sitio:** Orval `override.mutator` apunta a `web/packages/api-client/custom-fetch.ts` (escrito a mano; única excepción documentada en el `package.json` del paquete), que añade `credentials: 'same-origin'` y, en métodos que cambian datos, `X-CSRF-Token` leída de la cookie `__Host-omni_csrf`/`omni_csrf`.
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

El subagente `architect` no pudo ejecutarse en esta sesión (el modo automático rechaza lanzar subagentes porque un plugin modifica la llamada). Revisión propia contra ADR-0004/0006/0020/0031/0036 y `CLAUDE.md`:
- Límites: `platform/csrf`, `platform/mail` y `platform/ratelimit` no conocen `identity`; `identity` solo expone su paquete raíz; el frontend respeta el test de arquitectura (mutator dentro de `packages/api-client`, no en un módulo).
- Tenancy: tablas globales justificadas (usuario global, GLOSSARY); todas las transacciones con `WithoutTenant` y `reason` fijo; ninguna tabla nueva con `tenant_id`.
- Correcciones incorporadas: `TouchSession` condicional; jobs sin token en args; cookies mediante jar por si strict no soporta varios `Set-Cookie`; `$now` desde `clock` para probar caducidades.
- **Pendiente:** ejecutar `architect` sobre este plan al empezar `/iniciar-impl` (está en el prompt de implementación).
