# 0001 · Walking skeleton · Tareas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md). Rama de implementación: `feat/0001-walking-skeleton` (si se paraleliza, una rama por tarea: `feat/0001-walking-skeleton-tN`).

Orden: contrato → plataforma y datos → módulo → web → empaquetado → E2E. **Cada tarea deja el CI en verde**: los jobs `backend` y `frontend` se activan solos en cuanto existen `go.mod` y `web/package.json`.

```
T1 ─► T2 ─┬─► T3 ─┐
          └─► T4 ─┴─► T5 ─► T6 ─┐
          T4 ─► T9 ─────────────┤
T1 ─► T7 ─► T8 ─────────────────┴─► T10
```

## T1 · Contrato OpenAPI, go.mod, generación Go y job backend del CI  [estado: done]
- Módulo dueño: platform (contrato compartido con identity)
- Depende de: —
- Archivos probables: `go.mod`, `contracts/openapi/{openapi.yaml,paths/platform.yaml,paths/identity.yaml,schemas/*.yaml,README.md}`, `internal/platform/httpx/health/{cfg.yaml,generate.go,oapi.gen.go}`, `internal/modules/identity/adapters/http/{cfg.yaml,generate.go,oapi.gen.go}`, `.golangci.yml`, `.github/workflows/ci.yml` (job `backend`: drift, golangci-lint, `-race`, integración, govulncheck)
- Criterios de aceptación: el contrato describe `/healthz`, `/readyz`, `/api/v1/me` y `Problem` como spec §7; `go generate ./...` produce las dos interfaces strict server; `go build ./...` compila; job `backend` en verde. Si los `$ref` externos fallan, se añade el bundle de plan §3.
- Tests a ejecutar: `make gen && git diff --exit-code`, `go build ./...`, `golangci-lint run ./...`
- ¿Cambia contrato / migración / ADR?: contrato sí (nuevo); migración no; ADR no
- Paralelizable con: —

## T2 · Config, logging, db, migraciones y `omni migrate`  [estado: done]
- Módulo dueño: platform
- Depende de: T1
- Archivos probables: `internal/platform/{config,logging,db,migrate}/*.go` y tests, `migrations/{embed.go,<ts>_create_users.sql}`, `cmd/omni/main.go` (solo `migrate up|status`), `.env.example`
- Criterios de aceptación: `APP_ENV` ausente = production, valor desconocido = error; pool pgx; goose `Provider` sobre `*sql.DB` (`stdlib.OpenDBFromPool`) con `PostgresSessionLocker`; tabla `users` según spec §8.
- Tests a ejecutar: `go test -race ./internal/platform/...`; `go test -tags=integration ./internal/platform/migrate/...` (up/down/up; **dos migradores en paralelo** aplican una sola vez)
- ¿Cambia contrato / migración / ADR?: migración sí (primera); contrato no; ADR no
- Paralelizable con: T7

## T3 · Repositorio de usuarios con sqlc  [estado: done]
- Módulo dueño: identity
- Depende de: T2
- Archivos probables: `sqlc.yaml`, `db/queries/identity/users.sql`, `internal/modules/identity/adapters/postgres/{sqlcgen/*,repo.go,repo_integration_test.go}`, `internal/modules/identity/domain/user.go` (`User`, `ErrUserNotFound`), `internal/platform/id/id.go`, `Makefile` (drift incluye `sqlcgen`)
- Criterios de aceptación: `UpsertDevUser` de una sentencia con `RETURNING` (documentada como solo para dev); `GetUserByID` con timeout de 2 s que traduce "sin filas" a `domain.ErrUserNotFound`; IDs UUIDv7 desde `platform/id`.
- Tests a ejecutar: `go test -tags=integration ./internal/modules/identity/...` (**20 goroutines → 1 fila**, skill `/concurrency-test`; no encontrado → `ErrUserNotFound`)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T4, T7, T8

## T4 · HTTP de plataforma: servidor, health, auth y `omni api|all`  [estado: done]
- Módulo dueño: platform
- Depende de: T1, T2
- Archivos probables: `internal/platform/httpx/{server.go,requestid.go,accesslog.go,problem.go}` y tests, `internal/platform/httpx/health/handler.go`, `internal/platform/auth/{auth.go,anonymous.go}`, `internal/bootstrap/bootstrap.go` (sin identity todavía), `cmd/omni/main.go` (`api`, `all`)
- Criterios de aceptación: `/healthz` 200 sin BD; `/readyz` 503 con timeout 2 s; request id validado (≤ 64 `[A-Za-z0-9._-]`); access log con patrón de ruta y sin query, cuerpos, `Authorization` ni `Cookie`; timeouts del servidor y shutdown de 10 s; `api` nunca migra, `all` sí.
- Tests a ejecutar: `go test -race ./internal/platform/... ./cmd/...`; `go test -tags=integration ./internal/platform/httpx/...` (`/readyz` 200 y 503 al parar el contenedor)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T3, T7, T8

## T5 · Módulo identity: GET /me y autenticador de desarrollo  [estado: done]
- Módulo dueño: identity
- Depende de: T3, T4
- Archivos probables: `internal/modules/identity/{identity.go,module.go,app/ports.go,app/get_me.go,app/ensure_dev_user.go,adapters/http/handler.go}` y tests, `internal/bootstrap/bootstrap.go`
- Criterios de aceptación: `GET /api/v1/me` 200 `{id,email,display_name}` con principal; 401 sin principal o con `ErrUserNotFound`; 503 con cualquier otro error; `EnsureDevUser` + `DevAuthenticator` solo con `APP_ENV=development` (log WARN); `app/` no conoce errores de pgx; otros paquetes solo importan `identity` (raíz).
- Tests a ejecutar: `go test -race ./internal/modules/identity/... ./internal/bootstrap/...` (fake de repo; bootstrap en production/test no llama a `EnsureDevUser`)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T8, T9

## T6 · Integración de extremo a extremo del backend  [estado: done]
- Módulo dueño: platform
- Depende de: T5
- Archivos probables: `internal/bootstrap/bootstrap_integration_test.go`
- Criterios de aceptación: con Testcontainers y el router completo: en `development` → `GET /api/v1/me` 200 con `dev@omni.local`; en `production` → 401 y la fila no existe; `make check` en verde.
- Tests a ejecutar: `go test -tags=integration ./internal/bootstrap/...`, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T8, T9

## T7 · Workspace web, Orval, app dashboard y job frontend del CI  [estado: done]
- Módulo dueño: web
- Depende de: T1 (contrato)
- Archivos probables: `web/{package.json,pnpm-workspace.yaml,pnpm-lock.yaml,orval.config.ts,eslint.config.js,tsconfig.base.json}`, `web/packages/api-client/{package.json,src/**(generado)}`, `web/apps/dashboard/{package.json,vite.config.ts,vitest.config.ts,tsconfig.json,index.html,src/main.tsx,src/app/*,src/routes/{__root.tsx,index.tsx},src/routeTree.gen.ts}`, `.github/workflows/ci.yml` (job `frontend` con drift de Orval y `routeTree.gen.ts`), `Makefile`
- Criterios de aceptación: `pnpm -C web gen` genera cliente, hooks y mocks MSW; Router file-based con `defaultViewTransition`; Vite reenvía `/api` a `:8080`; Vitest con `passWithNoTests`; job `frontend` en verde.
- Tests a ejecutar: `pnpm -C web gen && git diff --exit-code web/`, `pnpm -C web lint && pnpm -C web typecheck && pnpm -C web test`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T2–T6, T9

## T8 · Feature `me`: pantalla "Hola, {nombre}" con estados  [estado: todo]
- Módulo dueño: web
- Depende de: T7
- Archivos probables: `web/apps/dashboard/src/features/me/{index.ts,api/useMe.ts,model/meState.ts,model/meState.test.ts,ui/MeCard.tsx,containers/MeContainer.tsx,containers/MeContainer.test.tsx}`, `src/routes/index.tsx`
- Criterios de aceptación: estados cargando, OK, no autenticado (401) y error con "Reintentar" accesible por teclado (spec §9); `ui/` no importa `api/`; tests con los mocks MSW de Orval.
- Tests a ejecutar: `pnpm -C web test`, `pnpm -C web typecheck`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T3–T6, T9

## T9 · Dockerfile, servicio en compose y Makefile  [estado: todo]
- Módulo dueño: platform
- Depende de: T4 (binario que arranca)
- Archivos probables: `Dockerfile`, `.dockerignore`, `docker-compose.yml`, `Makefile`, `.env.example`, `docs/guides/LOCAL_SETUP.md`
- Criterios de aceptación: `docker build .` → imagen distroless nonroot; `docker compose --profile app up` ejecuta `omni-migrate` y después `omni`, publicado en `127.0.0.1:8080` y sin valor por defecto de `APP_ENV`; `curl localhost:8080/healthz` → 200; `make dev` arranca `omni all` + Vite; `make check` comprueba drift de `*.gen.go`, `sqlcgen`, `routeTree.gen.ts` y `web/packages/api-client`.
- Tests a ejecutar: `docker build .`, `docker compose --profile app up -d --build` + curl, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T5–T8

## T10 · E2E con Playwright y `docker build` en CI  [estado: todo]
- Módulo dueño: platform
- Depende de: T6, T8, T9
- Archivos probables: `.github/workflows/ci.yml` (job `e2e`, paso `docker build`), `web/apps/dashboard/{playwright.config.ts,e2e/me.spec.ts}`, `web/package.json` (script `e2e`), `specs/0001-walking-skeleton/spec.md` (estado `Implemented`)
- Criterios de aceptación: job `e2e` (PostgreSQL + `omni all` con `APP_ENV=development` + Vite + Playwright ve "Hola, Dev") y `docker build` en verde; un cambio en el contrato sin `make gen` hace fallar el CI (se prueba una vez y se describe en "Cómo probarlo" del PR); todos los criterios de spec §12 marcados.
- Tests a ejecutar: CI de GitHub completo; `make e2e` local
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## Paralelismo
- Tras T1: **T2** (backend) y **T7** (web) en paralelo.
- Tras T2: **T3** (datos de identity) y **T4** (HTTP de plataforma) en paralelo.
- Tras T4: **T9** (empaquetado) en paralelo con T5/T6.
- **T8** (web) en paralelo con todo el backend: trabaja contra los mocks MSW de Orval.
- T10 cierra.
