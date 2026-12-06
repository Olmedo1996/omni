# 0003 · Tareas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md) · Rama de implementación: `feat/0003-identity-local-auth`

Orden: T1 → T2 → T3 → T4 → T5 → T6 → T7 → T8 → T9 → T10 → T11; frontend T12 → T13 → T14 en paralelo con el backend desde T1 (trabaja contra los mocks MSW); T15 al final.

Archivos que tocan varias tareas (ir **en serie**): `internal/bootstrap/bootstrap.go` y `cmd/omni/main.go` (T3, T5, T7, T8, T10), `internal/platform/config/config.go` (T3, T4), `internal/modules/identity/module.go` y `identity.go` (T7–T10), `adapters/http/handler.go` de identity (T7–T10), `shared/di/container.ts` y `modules/identity/presentation/routes.ts` del dashboard (T12–T14), `.env.example` (T3, T15).
Paralelizable sin choques: T4 y T6 entre sí y con T5; el bloque frontend T12–T14 con todo el backend.

## T1 · Contrato OpenAPI de autenticación, perfil y sesiones  [estado: todo]
- Módulo dueño: identity
- Depende de: —
- Archivos probables: `contracts/openapi/paths/identity.yaml`, `contracts/openapi/openapi.yaml`, `contracts/openapi/schemas/{me.yaml,auth.yaml}`, `contracts/openapi/responses/errors.yaml`, generados (`make gen`), `internal/modules/identity/adapters/http/handler.go` (stubs 501 de los métodos nuevos para que compile).
- Criterios de aceptación: los 13 endpoints de spec §7 con sus cuerpos, códigos y `code` documentados; `Me` con `locale`, `time_zone`, `email_verified`; `Session` y `SessionList`; respuestas comunes `Unauthorized`, `Forbidden`, `ValidationFailed`; Orval genera funciones y handlers MSW de todos.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: contrato (compatible: añade endpoints y campos)
- Paralelizable con: T2

## T2 · Migración de tablas de autenticación y consultas sqlc  [estado: todo]
- Módulo dueño: identity
- Depende de: —
- Archivos probables: `migrations/<ts>_create_auth_tables.sql`, `db/queries/identity/{users,identities,sessions,tokens}.sql`, `internal/modules/identity/adapters/postgres/sqlcgen/*` (generado), `internal/modules/identity/adapters/postgres/repo_integration_test.go`.
- Criterios de aceptación: esquema de spec §8 con todos los `CHECK`, índices únicos y parciales; consultas de plan §4 (caducidades con `$now`); `Down` reversible; el test de esquema RLS de la 0002 sigue en verde (tablas sin `tenant_id`); `omni_app` puede leer y escribir las tablas nuevas.
- Tests a ejecutar: `make test-int`
- ¿Cambia contrato / migración / ADR?: migración nueva
- Paralelizable con: T1

## T3 · Plataforma: configuración, rate limit por clave y colas  [estado: todo]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `internal/platform/config/{config.go,config_test.go}`, `internal/platform/ratelimit/{ratelimit.go,ratelimit_test.go,ratelimit_integration_test.go}`, `internal/platform/jobs/{jobs.go,jobs_test.go}`, `cmd/omni/main.go`, `.env.example`.
- Criterios de aceptación: variables de spec §7 con validación y defaults por entorno (plan §5); producción no arranca sin `APP_PUBLIC_URL`, `AUTH_SECRET`, `SMTP_HOST`, `SMTP_FROM`; `KeyedLimiter` con ventanas en minutos/horas y clave HMAC (el email nunca en claro en Valkey); `IPLimiter` mantiene su clave actual; cola `email`; soporte de jobs periódicos y `MaxAttempts` por kind.
- Tests a ejecutar: `go test ./internal/platform/...`; `make test-int`
- ¿Cambia contrato / migración / ADR?: configuración nueva
- Paralelizable con: T1, T2, T6

## T4 · `platform/mail`: envío SMTP  [estado: todo]
- Módulo dueño: platform
- Depende de: T3 (configuración SMTP)
- Archivos probables: `internal/platform/mail/{mail.go,smtp.go,mail_test.go,smtp_integration_test.go}`, `internal/platform/mail/mailtest/sender.go`, `go.mod`.
- Criterios de aceptación: `Sender` con implementación SMTP (`go-mail`, modos `none`/`starttls`/`tls`, timeout 10 s) y `mailtest.Sender` en memoria; el test de integración envía a Mailpit y lee el mensaje por su API; ningún log con destinatario ni cuerpo.
- Tests a ejecutar: `go test ./internal/platform/mail/...`; `make test-int`
- ¿Cambia contrato / migración / ADR?: dependencia nueva `go-mail` (justificar en el PR)
- Paralelizable con: T5, T6

## T5 · CSRF, `Principal` con sesión y cabeceras de seguridad  [estado: todo]
- Módulo dueño: platform
- Depende de: T3 (`AUTH_SECRET`, `APP_PUBLIC_URL`)
- Archivos probables: `internal/platform/csrf/{csrf.go,csrf_test.go}`, `internal/platform/auth/auth.go`, `internal/platform/httpx/headers.go`, `internal/bootstrap/bootstrap.go` (orden de middlewares), `web/apps/dashboard/index.html` (meta `referrer`).
- Criterios de aceptación: plan §5 (`csrf.Token`, `csrf.Protect` con `Origin`/`Sec-Fetch-Site` y token por sesión, comparación en tiempo constante, 403 `csrf_failed`); `GET`/`HEAD`/`OPTIONS` no se comprueban; `Cache-Control: no-store` en rutas de auth y `me`; `Referrer-Policy: no-referrer`.
- Tests a ejecutar: `go test ./internal/platform/csrf/... ./internal/platform/auth/... ./internal/bootstrap/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T4, T6

## T6 · Dominio de identity: contraseñas, Argon2id, sesiones y tokens  [estado: todo]
- Módulo dueño: identity
- Depende de: —
- Archivos probables: `internal/modules/identity/domain/{password.go,password_test.go,common-passwords.txt,session.go,session_test.go,token.go,errors.go,user.go}`, `internal/modules/identity/adapters/crypto/{argon2id.go,argon2id_test.go,random.go}`, `NOTICE` o cabecera de atribución de la lista.
- Criterios de aceptación: política de spec §5 con sus `code`; Argon2id m=19 MiB t=2 p=1, sal 16 B, PHC, `NeedsRehash`; semáforo con `AUTH_HASH_CONCURRENCY` y espera máx. 5 s (`ErrBusy` → 503) y su histograma `omni_auth_hash_wait_seconds`; caducidad de sesión (7 días sin uso / 30 máx.) con `clock`; tokens de 32 B base64url con hash SHA-256; validación de email, `locale` y zona horaria IANA (`time.LoadLocation`).
- Tests a ejecutar: `go test ./internal/modules/identity/domain/... ./internal/modules/identity/adapters/crypto/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T3, T4, T5

## T7 · Login, logout, autenticación por sesión y usuario de desarrollo  [estado: todo]
- Módulo dueño: identity
- Depende de: T1, T2, T3, T5, T6
- Archivos probables: `internal/modules/identity/app/{ports.go,login.go,logout.go,authenticate.go,ensure_dev_user.go,*_test.go}`, `internal/modules/identity/adapters/postgres/*`, `internal/modules/identity/adapters/http/{handler.go,cookies.go,handler_test.go}`, `internal/modules/identity/{identity.go,module.go}`, `internal/bootstrap/{bootstrap.go,bootstrap_test.go,bootstrap_integration_test.go}`, `internal/platform/auth/auth.go` (quitar `Anonymous` si queda sin uso).
- Criterios de aceptación: flujos "Login", "Petición autenticada" y "Logout" de spec §4; rate limit de login por email e IP; hash ficticio para emails inexistentes; rehash si cambian parámetros; cookies de spec §5 (nombres de desarrollo sin `Secure`); `TouchSession` condicional; `DevAuthenticator` eliminado; `dev@omni.local` confirmado con `DEV_USER_PASSWORD` solo en desarrollo; `GET /me` con campos nuevos; logs de seguridad sin PII; métricas `omni_auth_login_total`; con Valkey caído el login deja pasar y cuenta `omni_ratelimit_fail_open_total`.
- Tests a ejecutar: `go test ./internal/modules/identity/... ./internal/bootstrap/...`; `make test-int`
- ¿Cambia contrato / migración / ADR?: no (implementa T1)
- Paralelizable con: T12

## T8 · Registro, confirmación de email y correos  [estado: todo]
- Módulo dueño: identity
- Depende de: T4, T7
- Archivos probables: `internal/modules/identity/app/{signup.go,verify_email.go,resend_verification.go,send_email.go,*_test.go}`, `internal/modules/identity/adapters/jobs/*`, `internal/modules/identity/adapters/mail/{templates/*.tmpl,render.go,render_test.go}`, `internal/modules/identity/adapters/http/handler.go`, `internal/bootstrap/bootstrap.go` (`Workers()`).
- Criterios de aceptación: flujos "Registro" (incluidos email existente confirmado y sin confirmar) y "Confirmación de email" de spec §4; `SIGNUP_ENABLED`; 202 idéntico en todos los casos; jobs con `{user_id, locale}` únicos por `(kind, user_id)`; worker: tokens en tx, commit, SMTP fuera; reintento invalida el token anterior; plantillas es/en con enlace a `APP_PUBLIC_URL`; idioma desde `Accept-Language`; zona horaria del registro; rate limits de registro, reenvío y uso de token (spec §5); métricas `omni_auth_signup_total` y `omni_email_sent_total`.
- Tests a ejecutar: `go test ./internal/modules/identity/...`; `make test-int` (Mailpit)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T13

## T9 · Recuperación de contraseña  [estado: todo]
- Módulo dueño: identity
- Depende de: T8
- Archivos probables: `internal/modules/identity/app/{forgot_password.go,reset_password.go,*_test.go}`, `internal/modules/identity/adapters/jobs/send_password_reset.go`, plantillas, `adapters/http/handler.go`.
- Criterios de aceptación: flujo "Olvidé mi contraseña" de spec §4: 202 siempre, enlace de 1 h de un solo uso, reset en una tx que consume el token, cambia el hash, confirma el email, revoca todas las sesiones e invalida otros tokens de reset; rate limits de spec §5; métrica `omni_auth_password_reset_total`.
- Tests a ejecutar: `go test ./internal/modules/identity/...`; `make test-int`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T13, T14

## T10 · Perfil, cambio de contraseña, sesiones activas y limpieza  [estado: todo]
- Módulo dueño: identity
- Depende de: T7
- Archivos probables: `internal/modules/identity/app/{update_profile.go,change_password.go,sessions.go,cleanup.go,*_test.go}`, `internal/modules/identity/adapters/jobs/cleanup_auth.go`, `adapters/http/handler.go`, `internal/bootstrap/bootstrap.go` (periodic job).
- Criterios de aceptación: flujo "Perfil, contraseña y sesiones" de spec §4; 404 al tocar la sesión de otro usuario; cambiar contraseña revoca las demás sesiones; rate limit de cambio de contraseña por usuario; limpieza diaria con la retención de spec §8.
- Tests a ejecutar: `go test ./internal/modules/identity/...`; `make test-int`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T9 (si no tocan a la vez `handler.go`: en serie en la práctica), T14

## T11 · Tests de concurrencia, enumeración, aislamiento y logs  [estado: todo]
- Módulo dueño: identity
- Depende de: T8, T9, T10
- Archivos probables: `internal/modules/identity/adapters/http/{concurrency_integration_test.go,enumeration_integration_test.go,isolation_integration_test.go,logs_test.go}`.
- Criterios de aceptación: los tests de spec §11 "Concurrencia", "Aislamiento entre usuarios", "Enumeración" y "Logs" (skill `/concurrency-test`), con `-race`.
- Tests a ejecutar: `make test-int`; `make test-race`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T15 (parte de docs)

## T12 · Frontend: base de autenticación, login, logout y guardia  [estado: todo]
- Módulo dueño: web (módulo `identity` del dashboard)
- Depende de: T1 (contrato y mocks)
- Archivos probables: `web/orval.config.ts` (mutator), `web/packages/api-client/{custom-fetch.ts,package.json}`, `web/apps/dashboard/src/modules/identity/{domain,ports,adapters,application/use-cases}/**`, `presentation/{routes.ts,pages/login-page.tsx,components/login-form.tsx,hooks/**}`, `web/apps/dashboard/src/app/{query-client.ts,routes/*}`, `shared/di/container.ts`, `package.json` (react-hook-form, zod, @hookform/resolvers).
- Criterios de aceptación: `/login` con estados de spec §9; `?redirect=` solo acepta rutas internas; guardia en ruta de layout; 401 a mitad de uso → `/login?expired=1`; `X-CSRF-Token` y `credentials` añadidos solo por `custom-fetch.ts`; `/` detrás de la guardia con "cerrar sesión"; test de arquitectura en verde.
- Tests a ejecutar: `pnpm -C web lint && pnpm -C web typecheck && pnpm -C web test`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T2–T11

## T13 · Frontend: registro, confirmación, olvido y reset  [estado: todo]
- Módulo dueño: web
- Depende de: T12
- Archivos probables: `modules/identity/presentation/pages/{signup-page,verify-email-page,forgot-password-page,reset-password-page}.tsx`, componentes y hooks, casos de uso y adaptador.
- Criterios de aceptación: pantallas y estados de spec §9; el token se quita de la URL tras enviarlo; zona horaria del navegador en el registro (`Intl.DateTimeFormat().resolvedOptions().timeZone`); reenvío desde login y desde verificación fallida.
- Tests a ejecutar: `pnpm -C web test`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T8–T11

## T14 · Frontend: perfil, contraseña y sesiones activas  [estado: todo]
- Módulo dueño: web
- Depende de: T12
- Archivos probables: `modules/identity/presentation/pages/profile-page.tsx`, componentes `profile-form`, `change-password-form`, `sessions-list`, hooks y casos de uso.
- Criterios de aceptación: `/settings/profile` con los tres bloques de spec §9; cerrar la sesión actual equivale a logout; selector de zona horaria con `Intl.supportedValuesOf('timeZone')`.
- Tests a ejecutar: `pnpm -C web test`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T13 (si no tocan a la vez `routes.ts`), T9–T11

## T15 · E2E y documentación  [estado: todo]
- Módulo dueño: identity / platform
- Depende de: T7–T14
- Archivos probables: `web/apps/dashboard/e2e/{me.spec.ts,auth.spec.ts}`, `.github/workflows/ci.yml` (Mailpit en el job e2e), `.env.example`, `docs/guides/LOCAL_SETUP.md`, `docs/MULTITENANCY_SECURITY.md` §5, `docs/DOMAIN_MODEL.md` (Session, AuthIdentity), `specs/0003-identity-local-auth/spec.md` (estado Implemented y tabla criterio → test).
- Criterios de aceptación: E2E de spec §11 en verde en CI; documentación de las variables nuevas y de cómo entrar en desarrollo (`dev@omni.local` / `DEV_USER_PASSWORD`, Mailpit en `:8025`).
- Tests a ejecutar: `make check`; `make test-int`; `pnpm -C web e2e`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —
