# 0001 · Walking skeleton · Plan

Spec: [spec.md](spec.md) · ADRs: 0001, 0002, 0003, 0004, 0005, 0009, 0017, 0018, 0019, 0023, 0024 · Fecha: 2026-12-05

## 1. Enfoque

Construir el recorrido completo una sola vez y con lo mínimo, en este orden: **contrato → generación → plataforma → módulo `identity` → web → empaquetado y CI**. Todo lo que no pida la spec queda fuera aunque "vaya a hacer falta" (la 0002 añade `tx`, RLS, OTel, River, problem+json completo y depguard).

Versiones comprobadas el 2026-12-05 (proxy de Go y registro npm); el PR de implementación las fija en `go.mod` y `pnpm-lock.yaml`:

| Pieza | Versión | Pieza | Versión |
|---|---|---|---|
| Go (mise) | 1.27.4 | Vite | 8.4 |
| chi | v5.5.0 | React | 19.3 |
| pgx | v5.13.0 | TanStack Router / Query | 1.170 / 5.108 |
| goose (librería) | v3.30.2 | Orval | 8.51 |
| oapi-codegen / runtime | v2.9.0 / v1.9.1 | MSW | 3.0 |
| sqlc (mise) | 1.31.1 | Vitest | 5.1 |
| testcontainers-go | v0.45.0 | Playwright | 1.65 |
| google/uuid (UUIDv7) | v1.6.0 | TypeScript / Biome | 7.0 / 2.6 (ADR-0035) |

Ninguna es infraestructura nueva: todas están en TECH_STACK o en las ADR. No hace falta ADR nueva.

**Desviaciones en la implementación (2026-12-05):**
- **Biome en vez de ESLint** (Diego, 2026-12-06, ADR-0035): typescript-eslint solo admitía TypeScript `< 6.1`; con Biome se usa **TypeScript 7.0.2** como pedía el plan.
- **Versiones con al menos un día publicadas**: pnpm 12 bloquea por defecto las publicadas hace menos de 24 h (protección de cadena de suministro) y no se añaden excepciones. Actualizado el 2026-12-06 a lo último permitido.
- **Bundle del contrato desde T1**: oapi-codegen no resuelve `$ref` a otros archivos, así que se aplicó el plan B de §3 (`redocly bundle` → `contracts/openapi/dist/openapi.yaml`, generado y vigilado por el drift). Por eso `web/package.json` aparece en T1 y el job `backend` instala el workspace web.
- **`API_HOST`** (de la revisión): en desarrollo la API escucha en `127.0.0.1` para que el autenticador dev no sea accesible desde la red con `make dev`.
- **`ci.yml`**: los `if: hashFiles(...)` a nivel de job hacían inválido el workflow (ningún job llegaba a ejecutarse); se quitaron.

## 2. Estructura que se crea

```text
go.mod                                   # module github.com/Olmedo1996/omni
cmd/omni/main.go                         # subcomandos api | migrate | all
contracts/openapi/openapi.yaml           # info, servers, tags, $ref a paths/ y schemas/
contracts/openapi/paths/platform.yaml    # /healthz, /readyz
contracts/openapi/paths/identity.yaml    # /api/v1/me
contracts/openapi/schemas/{problem,health,me}.yaml
internal/platform/config/                # Config desde env; APP_ENV ausente = production
internal/platform/logging/               # slog JSON + LOG_LEVEL
internal/platform/db/                    # pgxpool + Ping con timeout
internal/platform/migrate/               # goose Provider sobre migrations embebidas + session locker
internal/platform/httpx/                 # servidor, request id, log de acceso, recover, shutdown, problem mínimo
internal/platform/httpx/health/          # handlers generados (tag platform) + implementación
internal/platform/auth/                  # Principal en context, interfaz Authenticator, middleware
internal/platform/id/                    # NewV7() (envoltorio mínimo de google/uuid)
internal/modules/identity/identity.go    # API pública: Service, DevAuthenticator, New
internal/modules/identity/domain/user.go
internal/modules/identity/app/{ports.go,get_me.go,ensure_dev_user.go}
internal/modules/identity/adapters/postgres/   # repo sobre sqlc
internal/modules/identity/adapters/http/       # strict server generado (tag identity) + handler
internal/modules/identity/module.go
internal/bootstrap/bootstrap.go          # composition root
migrations/<timestamp>_create_users.sql  # embebidas con embed.FS (migrations/embed.go)
db/queries/identity/users.sql
sqlc.yaml
Dockerfile                               # multi-stage → distroless nonroot
web/pnpm-workspace.yaml, web/package.json
web/apps/dashboard/                      # Vite + React + Router + Query
web/apps/dashboard/src/routes/{__root.tsx,index.tsx}
web/apps/dashboard/src/features/me/{index.ts,api/,model/,ui/,containers/}
web/apps/dashboard/e2e/me.spec.ts        # Playwright
web/packages/api-client/                 # GENERADO por Orval (+ package.json a mano)
web/orval.config.ts
```

Decisión de plan: el E2E vive en `web/apps/dashboard/e2e/` (junto a su app y su `playwright.config.ts`), no en `tests/e2e/`, para usar el mismo `node_modules`. `tests/` se crea cuando haya E2E entre apps.

## 3. Contrato y generación

- OpenAPI 3.0.3 (máxima compatibilidad entre oapi-codegen y Orval). Tags `platform` e `identity`.
- **oapi-codegen** dos veces con `output-options.include-tags`:
  - `internal/platform/httpx/health/oapi.gen.go` (tag `platform`): `chi-server` + `strict-server` + `models`.
  - `internal/modules/identity/adapters/http/oapi.gen.go` (tag `identity`).
  Cada paquete lleva `//go:generate oapi-codegen -config cfg.yaml ../../.../openapi.yaml`. Ambos `Handler` se montan en el mismo router chi.
- **Riesgo**: referencias `$ref` a archivos externos. kin-openapi (que usa oapi-codegen) las admite; si el código generado sale mal, T1 añade un paso de *bundle* (`@redocly/cli bundle` en `pnpm gen`, archivo `contracts/openapi/dist/openapi.yaml` generado y comprobado por drift) y ambos generadores leen el bundle.
- **Orval** (`web/orval.config.ts`): `client: 'react-query'`, `httpClient: 'fetch'`, `mock: true` (MSW), `baseUrl` vacío (rutas relativas, `/api/v1/...` pasa por el proxy de Vite). Un *mutator* propio no hace falta todavía.
- `make gen`: `go generate ./...` → `sqlc generate` → `pnpm -C web gen`. El paso drift del CI es `make gen && git diff --exit-code` (ya existe en `ci.yml`, se amplía a la web).

## 4. Datos

- `migrations/<YYYYMMDDHHMMSS>_create_users.sql` (goose, `-- +goose Up/Down`), contenido exacto de spec §8. El Down borra la tabla pero **no** la extensión (puede usarla otra migración futura).
- `infrastructure/postgres/init/01-init.sql` ya crea `citext` en desarrollo; la migración usa `IF NOT EXISTS`, así que vale en ambos.
- `db/queries/identity/users.sql`:
  - `UpsertDevUser :one` (solo para el usuario dev; el registro de la 0003 no la reutiliza) → `INSERT INTO users (id,email,display_name) VALUES ($1,$2,$3) ON CONFLICT (email) DO UPDATE SET email = users.email RETURNING id, email, display_name;`
    (el `DO UPDATE` no-op permite `RETURNING` en una sola sentencia y atómica también con N concurrentes; no cambia `updated_at`).
  - `GetUserByID :one`.
- `sqlc.yaml`: engine postgresql, `sql_package: pgx/v5`, salida en `internal/modules/identity/adapters/postgres/sqlcgen/`, overrides `uuid → github.com/google/uuid.UUID`, `citext → string`.

## 5. Flujo de arranque y transacciones

`omni all`:
1. `config.Load()` (falla si `DATABASE_URL` vacío).
2. `migrate.Up(ctx, sqlDB)` con goose `Provider` + `lock.NewPostgresSessionLocker()` (bloqueo asesor de sesión: dos `migrate` a la vez se esperan, no se pisan). goose necesita `*sql.DB`: se obtiene con `stdlib.OpenDBFromPool(pool)` (pgx) y se cierra al terminar.
3. `bootstrap.Build(cfg, pool)`: construye `identity.Module`. Si `cfg.Env == development`: `identity.EnsureDevUser(ctx)` (una sentencia `UpsertDevUser`, idempotente) → `DevAuthenticator{userID}`. Si no: `auth.Anonymous{}` (siempre sin principal).
4. Router chi: `RequestID` (acepta el entrante solo si ≤ 64 caracteres `[A-Za-z0-9._-]`) → `AccessLog` (patrón de ruta de chi, sin query string) → `Recoverer` → handler `health` (sin auth) y, en un `chi.Group` con `auth.Middleware(authenticator)`, el handler de identity. No se usa `Route("/api/v1")` porque los paths del contrato ya llevan el prefijo.
5. `http.Server` con `ReadHeaderTimeout 5s`, `ReadTimeout 15s`, `WriteTimeout 15s`, `IdleTimeout 60s`; `signal.NotifyContext(SIGINT, SIGTERM)` → `Shutdown` con 10 s.

`omni api`: igual sin el paso 2. `omni migrate up|status`: solo el paso 2.

No hay transacciones multi-sentencia ni llamadas de red dentro de transacción. Sin jobs.

**Contexto y errores en `GET /me`:** el handler lee `auth.PrincipalFrom(ctx)`; sin principal → `401` problem. `app.GetMe(ctx, userID)` no conoce la infraestructura: el repositorio (con timeout de contexto de 2 s) traduce "sin filas" a `domain.ErrUserNotFound` y envuelve el resto. El adapter HTTP mapea `ErrUserNotFound` → `401` (usuario borrado = sesión inválida) y cualquier otro error → `503`. `/readyz`: `pool.Ping` con `context.WithTimeout(2s)`.

**Problem mínimo**: `httpx.WriteProblem(w, status, title)` con `type: about:blank`. Los tipos del contrato (`Problem`) son los generados.

## 6. Autenticación de desarrollo (seguridad)

- `auth.Authenticator` interfaz: `Authenticate(r *http.Request) (Principal, bool)`. Dos implementaciones ya (`Anonymous`, `identity.DevAuthenticator`) y una tercera en la 0003 (sesión): cumple la regla de "≥2 implementaciones".
- `config`: `APP_ENV` solo acepta `development|test|production`; ausente = `production`; valor desconocido = error de arranque. El autenticador dev solo se monta si `== development`, y al hacerlo se registra un log `WARN dev authenticator enabled`.
- Test unitario de `bootstrap`: con `production` y `test` el autenticador es `Anonymous` y no se llama a `EnsureDevUser` (fake que falla si se llama).

## 7. Web

- `web/package.json` (raíz del workspace) con scripts `dev`, `gen`, `lint`, `typecheck`, `test`, `e2e` que delegan con `pnpm -r`/`--filter`.
- `apps/dashboard`: Vite (`server.proxy['/api'] = 'http://localhost:8080'`), React, TanStack Router **file-based** con su plugin de Vite (`src/routes/__root.tsx`, `src/routes/index.tsx`; `routeTree.gen.ts` generado y en el drift), `defaultViewTransition: true`, QueryClient (`retry: 1` salvo 401, `gcTime` 5 min).
- Feature `me`: `api/useMe.ts` envuelve el hook generado `useGetMe` y normaliza el estado (`ok | unauthenticated | error`) en `model/` puro; `ui/MeCard.tsx` solo props; `containers/MeContainer.tsx` conecta; `index.ts` exporta `MeContainer`.
- Biome (lint + formato, reglas de hooks de React) y `tsc --noEmit` con TypeScript 7 (ADR-0035). Sin Tailwind ni boundaries (0006). Vitest con `passWithNoTests` hasta que exista el primer test.
- Tests Vitest + Testing Library con los handlers MSW generados por Orval y sobreescritos para 401 y 500.
- Playwright: en CI el job E2E arranca `omni all` (APP_ENV=development) contra un servicio PostgreSQL y `pnpm -C web/apps/dashboard dev`; el test abre `/` y espera "Hola, Dev".

## 8. Empaquetado

- `Dockerfile`: `golang:1.27-bookworm` construye con `CGO_ENABLED=0 -trimpath -ldflags "-s -w -X main.version=$VERSION"` → `gcr.io/distroless/static-debian12:nonroot`. `ENTRYPOINT ["/omni"]`, `CMD ["api"]`.
- `docker-compose.yml`: puerto publicado como `127.0.0.1:${API_PORT:-8080}:8080` y `APP_ENV: ${APP_ENV}` sin valor por defecto (el `.env` de desarrollo lo fija); servicio `omni-migrate` (`command: ["migrate","up"]`, `restart: "no"`) y `omni` (`command: ["api"]`, `depends_on: omni-migrate: service_completed_successfully, postgres: service_healthy`), ambos `profiles: ["app"]`, `DATABASE_URL` hacia `postgres:5432`. Sin healthcheck de contenedor en esta spec (distroless no trae `curl` y añadir un subcomando solo para eso es funcionalidad no pedida): el criterio de aceptación se comprueba con `curl` desde el host.
- Makefile: `dev` pasa a `go run ./cmd/omni all & pnpm -C web dev`; `migrate` ya existe; nuevo `app-up` (`docker compose --profile app up -d --build`); `check` amplía el drift a `web/packages/api-client`, `*.gen.go` y `sqlcgen`.

## 9. CI (`.github/workflows/ci.yml`)

Los jobs se activan solos al aparecer `go.mod` y `web/package.json`, así que **cada tarea deja su parte del CI en verde**: T1 trae `.golangci.yml` y el job `backend` real; T2/T3 amplían el drift a `sqlcgen`; T7 el drift de Orval y de `routeTree.gen.ts`; T10 añade E2E y `docker build`.


- `backend`: mise → `make gen && git diff --exit-code` → golangci-lint → `go test -race ./...` → `go test -tags=integration ./...` (Docker disponible en `ubuntu-latest`) → govulncheck → `docker build .`.
- `frontend`: mise → install → `pnpm -C web gen && git diff --exit-code web/packages/api-client` → lint → typecheck → test.
- `e2e` (nuevo, `needs: [backend, frontend]`): servicio `postgres` (misma imagen que el compose), `go run ./cmd/omni all &`, espera a `/readyz`, `pnpm exec playwright install --with-deps chromium`, `pnpm -C web e2e`.
- golangci-lint v2: `.golangci.yml` mínimo (`errcheck`, `govet`, `staticcheck`, `revive`, `gosec`, `bodyclose`, `noctx`), excluye `*.gen.go` y `sqlcgen`.

## 10. Riesgos y mitigaciones

| Riesgo | Mitigación |
|---|---|
| Autenticador dev activo en producción | `APP_ENV` ausente = production, valor desconocido = error, test de bootstrap, log WARN |
| Alta concurrente del usuario dev duplica filas | `UNIQUE` en `email` + upsert de una sentencia; test con 20 goroutines |
| Dos `migrate` simultáneos | `PostgresSessionLocker` de goose; test de integración con 2 migradores en paralelo |
| `$ref` externos rompen un generador | Bundle con redocly (fallback descrito en §3) |
| Logs con datos sensibles | Access log solo con método, patrón de ruta (sin query string), estado, duración, request id; test que comprueba que no aparecen `Authorization`, `Cookie` ni query strings |
| Autenticador dev accesible desde la red local | Compose publica en `127.0.0.1`; `APP_ENV` sin valor por defecto en el compose |
| `/me` lento con la BD caída | Timeout de contexto de 2 s en el repositorio |
| Versiones de toolchain distintas en local y CI | Todo por mise; Go del `go.mod` = `toolchain go1.27.4` |

## 11. Plan de tests (resumen)

| Nivel | Qué | Dónde |
|---|---|---|
| Unit Go | config, bootstrap (dev vs prod), `GetMe` con fake, handlers health y me (200/401/503), access log sin cabeceras sensibles | `*_test.go` junto al código |
| Integración Go | migración up/down/up, migración concurrente, upsert concurrente ×20 = 1 fila, `/readyz` 200/503 | `//go:build integration`, Testcontainers `pgvector/pgvector:0.8.7-pg18-trixie` |
| Web unit | estados ok / 401 / error + reintentar; `model` puro | Vitest + MSW |
| E2E | "Hola, Dev" | Playwright en CI y `make e2e` |
