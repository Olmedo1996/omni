# 0001 · Walking skeleton

**Estado:** Implemented (2026-12-05; aprobada por Diego el 2026-12-05) · **Módulo dueño:** platform (con `identity` para `users` y `GET /me`, y `web` para la pantalla) · **Fecha:** 2026-12-05

> Tarea 0.12 de [06_ROADMAP_FASES](../../docs/plan/06_ROADMAP_FASES.md) y primera línea del backlog de la [spec 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). Cierra la Fase 0.

## 1. Problema

El repo tiene documentación, ADRs y herramientas, pero ni una línea de código: no hay `go.mod` ni `web/package.json`, y los trabajos `backend` y `frontend` del CI están desactivados. Cada spec siguiente necesita una base que ya compile, migre, genere código desde el contrato, se pruebe y pase el CI. Si esa base se construye a trozos dentro de specs de negocio, cada PR mezcla decisiones de infraestructura con funcionalidad y el CI tarda en ponerse verde.

Un *walking skeleton* recorre **todas las capas una vez y con lo mínimo**: contrato OpenAPI → código Go generado → caso de uso → PostgreSQL → cliente Orval → pantalla React → CI. Lo que falle aquí falla barato.

## 2. Objetivos / No objetivos

### Objetivos
- Binario `cmd/omni` con los subcomandos `api`, `migrate` y `all`.
- `/healthz` y `/readyz` para saber si el proceso vive y si puede atender.
- Una migración (goose) con la extensión `citext` y la tabla `users` mínima.
- `GET /api/v1/me` implementado sobre la interfaz *strict server* que genera oapi-codegen desde `contracts/openapi/`.
- Usuario de desarrollo creado de forma idempotente al arrancar, **solo en desarrollo**, para que `/me` tenga algo que devolver hasta que exista el login (spec 0003).
- Workspace pnpm en `web/` con `apps/dashboard` y `packages/api-client` (generado por Orval) y una pantalla que llama a `/me`.
- `Dockerfile` del backend y servicio `omni` en `docker-compose.yml` (perfil `app`), publicado solo en `127.0.0.1` porque en desarrollo `/me` no pide login.
- CI verde: código generado al día (drift), lint, typecheck, tests unitarios, `-race`, integración con PostgreSQL real y una prueba E2E.

### No objetivos (van en la spec indicada)
- Login, sesiones, cookies, CSRF → 0003. Tenants y membresías → 0004.
- `tx.WithTenant`, RLS, UUIDv7 en `platform/id` como paquete completo, errores problem+json completos, OpenTelemetry, River, rate limit, límites de módulos Go en CI (depguard) → 0002.
- Subcomandos `ingest`, `worker`, `realtime` → la spec que los necesite.
- Diseño (Tailwind, shadcn, `packages/ui`), i18n es/en, límites de features con Biome (ADR-0035), shell de la app → 0006.
- Servir el frontend en producción y el compose de producción → 0034.
- Valkey, S3 y Mailpit no se usan todavía (siguen en el compose de desarrollo).

## 3. Actores, tenant y permisos

- **Desarrollador** (Diego o una sesión de Claude) que levanta el entorno, y **CI**.
- **Usuario de desarrollo** `dev@omni.local`: existe solo si `APP_ENV=development`.
- **Tenant:** ninguno. La tabla `users` es **global** y no lleva `tenant_id` (decisión de la spec 0000 §14: usuarios globales + membresías). Ser usuario no da acceso a ningún tenant; el acceso lo dará la membresía en la 0004. Esta spec no crea datos de negocio, así que la regla "todo dato de negocio lleva `tenant_id`" no se aplica a nada de lo que añade.
- **Permisos de `GET /api/v1/me`:** requiere un usuario autenticado. En esta spec el único autenticador es el de desarrollo; en cualquier otro entorno responde `401`.

## 4. Flujos

### Principal (desarrollo)
1. `make dev` levanta la infraestructura y ejecuta `omni all`.
2. `omni all` aplica las migraciones pendientes, crea (o encuentra) `dev@omni.local` y arranca la API en `API_PORT` (8080).
3. El desarrollador abre el dashboard (Vite, `http://localhost:5173`). Vite reenvía `/api/*` al backend.
4. La pantalla llama a `GET /api/v1/me` con el hook generado por Orval y muestra "Hola, Dev".

### Alternativos y de fallo
- **Base de datos caída al arrancar `all` o `migrate`:** el proceso termina con código distinto de 0 y un log claro; no arranca a medias.
- **Base de datos caída con la API ya arrancada:** `/healthz` sigue en `200`; `/readyz` responde `503`; `/me` responde `503` en menos de 3 s (la consulta lleva timeout).
- **Entorno distinto de desarrollo:** no se crea el usuario dev y `/me` responde `401`. La pantalla muestra el estado "no has iniciado sesión".
- **Backend apagado o error de red:** la pantalla muestra un estado de error con botón "Reintentar".
- **`api` con migraciones pendientes:** `api` nunca migra. Arranca igualmente (las migraciones son *expand/contract*), y `/readyz` informa del estado de la base de datos, no de las migraciones. **Excepción de desarrollo:** con `APP_ENV=development`, `api` crea el usuario dev al arrancar, así que necesita la BD disponible y la tabla `users`; si no, termina con código ≠ 0 (en desarrollo se usa `all`, que migra antes).
- **Señal de parada (SIGINT/SIGTERM):** la API deja de aceptar conexiones y espera a las peticiones en curso con un límite (10 s) antes de salir.

## 5. Reglas de negocio e invariantes

- **Email de usuario único sin distinguir mayúsculas** (`citext` + `UNIQUE`). Mejora sobre Chatwoot, donde `users.email` no es único en BD.
- **Usuario dev solo en local:** el compose publica la API en `127.0.0.1` y no da valor por defecto a `APP_ENV` (lo fija `.env`), para que nadie en la red entre como `dev@omni.local`.
- **Usuario dev solo en la máquina local también fuera de Docker:** con `APP_ENV=development` la API escucha en `127.0.0.1` salvo que `API_HOST` diga otra cosa (el contenedor usa `API_HOST=0.0.0.0` y el compose lo publica solo en `127.0.0.1`). En los demás entornos escucha en todas las interfaces.
- **Usuario dev solo en desarrollo:** el autenticador de desarrollo solo se registra si `APP_ENV=development`. Si `APP_ENV` falta o tiene otro valor, se trata como producción (por defecto seguro).
- **`api` nunca migra**; solo `migrate` y `all` lo hacen.
- Los IDs de `users` son UUIDv7 generados en Go (ADR-0018).

## 6. Concurrencia e idempotencia

- **Alta del usuario dev:** varios procesos `all` pueden arrancar a la vez (dos terminales o varias réplicas en CI). Mecanismo: una sola sentencia `INSERT … ON CONFLICT (email) DO UPDATE` sin cambios reales `… RETURNING` (con `DO NOTHING` + `SELECT` aparte, una lectura concurrente puede no ver la fila). Resultado: siempre una fila. Esta consulta es **solo para el usuario dev**: el registro real de la 0003 no debe reutilizarla, porque enlazaría en silencio con una cuenta existente. Arrancar N veces es idempotente.
- **Migraciones concurrentes:** goose toma un bloqueo de sesión de PostgreSQL (`pg_advisory_lock`) para que dos `migrate` simultáneos no apliquen la misma migración dos veces. Verificado: goose v3 ofrece `lock.NewPostgresSessionLocker` (plan §5).
- **`GET /me`:** solo lectura, sin efectos.

## 7. Contratos

Fuente de verdad: `contracts/openapi/openapi.yaml` (OpenAPI 3.x) con `paths/platform.yaml`, `paths/identity.yaml` y `schemas/`.

| Método y ruta | Respuesta OK | Errores | Notas |
|---|---|---|---|
| `GET /healthz` | `200 {"status":"ok"}` | — | Liveness. No toca dependencias. Fuera de `/api/v1`. |
| `GET /readyz` | `200 {"status":"ok"}` | `503` problem+json | Readiness. `SELECT 1` con límite de 2 s. Fuera de `/api/v1`. |
| `GET /api/v1/me` | `200 {"id","email","display_name"}` | `401`, `503` problem+json | `id` UUID, `email` string, `display_name` string. |

- **Errores:** cuerpo `application/problem+json` mínimo con `type`, `title` y `status`. La 0002 lo completa (`detail`, `instance`, código de error, trace id) sin romper estos campos.
- **Eventos de dominio y realtime:** ninguno.
- **Generación:** `oapi-codegen` (strict server, router Chi) para Go; Orval (cliente fetch + hooks de TanStack Query + mocks MSW) en `web/packages/api-client`. `make gen` regenera todo; el CI falla si hay diferencias.

## 8. Datos

Una migración goose con nombre por timestamp en `migrations/`:
- `CREATE EXTENSION IF NOT EXISTS citext;`
- Tabla `users`: `id uuid PRIMARY KEY` (UUIDv7 desde Go), `email citext NOT NULL UNIQUE`, `display_name text NOT NULL`, `created_at timestamptz NOT NULL DEFAULT now()`, `updated_at timestamptz NOT NULL DEFAULT now()`.
- Sin `tenant_id` (usuario global). Sin columnas de credenciales: la 0003 las añade en `auth_identities` (ADR-0031) con una migración nueva.
- Consultas sqlc en `db/queries/identity/users.sql`: alta idempotente por email y lectura por id.
- Retención: el usuario dev es un dato de desarrollo; no existe fuera de `APP_ENV=development`.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (tabla/campo @ v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Usuario | `users` global, con credenciales Devise, tokens, OTP y disponibilidad en la misma tabla; `email` sin índice único ([chatwoot-data-model.md](../../docs/research/chatwoot-data-model.md)) | `users` global mínima; email `citext` único | Evitar usuarios duplicados por mayúsculas o carreras; credenciales y métodos de login en `auth_identities` (0003, ADR-0031) |
| Pertenencia a la cuenta | `account_users` | `memberships` (0004) | Fuera de esta spec |
| Perfil del usuario actual | `GET /api/v1/profile` | `GET /api/v1/me` | Nombre corto y estándar; el contrato lo define omni, no se copia el de Chatwoot |

## 9. UX

Una pantalla en `web/apps/dashboard`, ruta `/`, dentro de la feature `me` (`features/me/{index.ts,api,ui,containers}`):
- **Cargando:** texto "Cargando…" (o esqueleto simple), sin parpadeo si responde en < 200 ms.
- **OK:** "Hola, {display_name}" y el email debajo.
- **No autenticado (`401`):** "No has iniciado sesión". En la 0003 se convierte en redirección al login.
- **Error (red, `5xx`):** "No se pudo conectar con el servidor" + botón "Reintentar" (accesible por teclado).
- Sin estilos de diseño todavía y textos en español fijos (la 0006 introduce i18n y `packages/ui`).
- TanStack Router con `defaultViewTransition` activado desde el inicio (ADR-0023), aunque haya una sola ruta.

## 10. Observabilidad y auditoría

- Logs JSON con `log/slog` a stdout: arranque (versión, rol, puerto), migraciones aplicadas, una línea por petición HTTP (método, **patrón de ruta** de chi sin query string, estado, duración, request id). **Nunca** cuerpos, query strings, cabeceras de autenticación ni cookies.
- Request id en cabecera `X-Request-Id`: se acepta el entrante solo si tiene ≤ 64 caracteres `[A-Za-z0-9._-]`; si no, se genera uno nuevo.
- Nivel con `LOG_LEVEL`. Sin OTel ni métricas todavía (0002). Sin auditoría.

## 11. Tests

- **Unitarios Go:** caso de uso de `me` con fake del repositorio (OK, no autenticado); handler HTTP contra la interfaz generada (200, 401, 503); parseo de config (`APP_ENV` ausente = producción).
- **Integración Go** (`//go:build integration`, Testcontainers con la imagen del compose): migración aplica y es reaplicable; alta del usuario dev idempotente; **concurrencia**: 20 goroutines ejecutan el alta a la vez → exactamente 1 fila (skill `/concurrency-test`); `/readyz` 200 con BD y 503 al pararla.
- **Aislamiento de tenant:** no aplica (sin datos de negocio). Se deja constancia para que la suite de la 0005 empiece desde aquí.
- **Frontend:** Vitest + Testing Library + MSW con los mocks generados por Orval: estados OK, 401 y error con reintento.
- **E2E:** Playwright en `tests/e2e/` (o `web/apps/dashboard/e2e/`, lo decide el plan): con backend en desarrollo y PostgreSQL reales, abre `/` y ve "Hola, Dev".
- **CI:** gitleaks; `docker build` del backend (sin publicar); `make gen` + `git diff --exit-code` (Go, sqlc y Orval); golangci-lint; Biome + typecheck; `go test -race ./...`; integración; Vitest; E2E; govulncheck.

## 12. Criterios de aceptación

Verificados en el PR de implementación (2026-12-05); entre paréntesis, el test o la prueba que lo cubre.

- [x] Dado el repo recién clonado con las herramientas de `mise`, cuando ejecuto `make dev`, entonces en `http://localhost:5173` veo "Hola, Dev". (E2E `web/apps/dashboard/e2e/me.spec.ts`, job `e2e`)
- [x] Dado `omni api` en marcha, cuando llamo a `GET /healthz`, entonces recibo `200` aunque PostgreSQL esté parado. (`TestHealthz_OKEvenWhenDatabaseIsDown`, `TestDatabaseDown_ProbesAndMe`)
- [x] Dado PostgreSQL parado, cuando llamo a `GET /readyz`, entonces recibo `503` en menos de 3 s. (`TestDatabaseDown_ProbesAndMe`, `TestDatabaseUnreachable_AnswersWithinTimeout`)
- [x] Dado `APP_ENV` ausente o distinto de `development`, cuando llamo a `GET /api/v1/me`, entonces recibo `401` problem+json y no existe la fila `dev@omni.local`. (`TestMe_OutsideDevelopment`, `TestSelectAuthenticator_OutsideDevelopmentIsAnonymous`, `TestLoad_AppEnv`)
- [x] Dados 20 arranques concurrentes del alta del usuario dev, entonces hay exactamente 1 fila en `users`. (`TestConcurrent_UpsertDevUserCreatesOneRow`)
- [x] Dado un cambio en `contracts/openapi/` sin ejecutar `make gen`, entonces el CI falla en el paso de drift. (pasos "Generado al día" de `backend` y `frontend`; probado a mano, ver PR)
- [x] Dado `docker compose --profile app up`, entonces el servicio `omni` migra, arranca y `/healthz` responde `200`. (probado a mano con `make app-up`; no automatizado en CI)
- [x] El CI construye la imagen Docker del backend (sin publicarla). (paso "Imagen Docker" del job `backend`)
- [x] `make check` y el CI de GitHub (backend, frontend, secrets) en verde en el PR de implementación.
- [x] Ningún log contiene cuerpos de petición, query strings, cookies ni cabeceras `Authorization`. (`TestAccessLog_NoSensitiveData`)

## 13. Rollout

- No hay datos previos ni usuarios: sin migración de datos ni feature flags.
- Implementación en la rama `feat/0001-walking-skeleton`, en varios PRs pequeños si el plan lo divide (contrato primero).
- Al fusionar, los trabajos `backend` y `frontend` del CI se activan solos (`hashFiles`).

## 14. Clarificaciones

- P: ¿Qué devuelve `GET /me` sin login? → R: Usuario de desarrollo fijo creado idempotentemente al arrancar, solo en desarrollo; `401` en otro entorno. La 0003 sustituye el autenticador. (Diego, 2026-12-05)
- P: ¿Qué crea la migración? → R: `citext` + `users` mínima sin `tenant_id` (usuario global). (Diego, 2026-12-05)
- P: ¿Un usuario global ve todas las empresas? → R: **No.** Global = un login por persona; el acceso a cada tenant lo da la membresía (0004). Al registrarse tiene cero tenants. Tenant = empresa cliente, no un sector de una empresa (los sectores son inboxes y equipos). Anotado en `docs/GLOSSARY.md`. (Diego, 2026-12-05)
- P: ¿Qué devuelve `/me`? → R: `{id, email, display_name}`. (Diego, 2026-12-05)
- P: ¿Subcomandos? → R: `api`, `migrate`, `all`; `all` migra y arranca, `api` nunca migra. (Diego, 2026-12-05)
- P: ¿Salud? → R: `/healthz` (liveness) y `/readyz` (BD con timeout), en el contrato y fuera de `/api/v1`; la API de negocio en `/api/v1`. (Diego, 2026-12-05)
- P: ¿Docker Compose? → R: `Dockerfile` del backend + servicio `omni` con perfil `app`; Vite reenvía `/api` en desarrollo; servir el frontend en producción queda para la 0034. (Diego, 2026-12-05)
- P: ¿Pantalla React? → R: Una, "Hola, {nombre}", con estados; sin diseño ni i18n (0006). (Diego, 2026-12-05)
- P: ¿CI? → R: drift, lint, typecheck, unitarios, `-race`, integración con concurrencia y E2E Playwright; depguard en la 0002. (Diego, 2026-12-05)

### Clarificaciones (2026-12-05)
- P: ¿`APP_ENV` ausente cuenta como desarrollo o producción? → R: **Producción.** El usuario dev solo existe con `APP_ENV=development` explícito. (Diego, 2026-12-05)
- P: ¿Ruta del módulo Go? → R: `github.com/Olmedo1996/omni`. (Diego, 2026-12-05)
- P: ¿E2E en cada PR o nocturno? → R: **En cada PR** mientras sea pequeño; pasa a nocturno si crece. (Diego, 2026-12-05)
- P: ¿El CI publica imagen Docker? → R: **No.** Solo comprueba que la imagen se construye; publicar va en la 0034. (Diego, 2026-12-05)

## 15. Preguntas abiertas
Ninguna.

### Pendientes para specs siguientes (de la revisión de arquitectura)
- **0002:** un solo rol de BD (`omni`, dueño de las tablas) ignora la RLS; la 0002 debe usar un rol de aplicación separado o `FORCE ROW LEVEL SECURITY`.
- **0003:** retirar `DevAuthenticator` y la consulta de alta del usuario dev (o dejarlos tras una bandera explícita solo para desarrollo), y no reutilizar esa consulta en el registro.
