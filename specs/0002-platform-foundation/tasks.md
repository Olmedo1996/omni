# 0002 · Tareas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md) · Rama de implementación: `feat/0002-platform-foundation`

Orden: T1 → T2 → T3a → T3b → T4 → T5 → T6 → T7 → T8 → T9 → T10. T11 y T12 en cualquier momento, en paralelo.

`internal/bootstrap/bootstrap.go` y `cmd/omni/main.go` los tocan T2, T3b, T6, T8, T9 y T10: esas tareas van **en secuencia** (nunca dos a la vez en worktrees distintos). Lo que sí se puede paralelizar sin choques: T1 con T2/T3a, T4–T5 con T6 si se respeta el orden de esos dos archivos, y T11/T12 con todo.

## T1 · `platform/id` completo y `platform/clock`  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `internal/platform/id/{id.go,id_test.go}`, `internal/platform/clock/{clock.go,clock_test.go}`, `internal/modules/identity/**` (cambiar `id.NewV7()` por `id.New()`).
- Criterios de aceptación: `id.New()` devuelve UUID versión 7 sin error; `id.Parse` acepta UUID válidos y rechaza el resto con error; `id.Generator` (interfaz) con `id.Random` y `id.Fixed` para tests; `clock.Clock` con `System` y `Fixed`. `identity` usa `id.New()`.
- Tests a ejecutar: `go test ./internal/platform/id/... ./internal/platform/clock/... ./internal/modules/identity/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T2, T3a

## T2 · problem+json completo  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `contracts/openapi/schemas/problem.yaml`, `contracts/openapi/openapi.yaml` (`components/responses/TooManyRequests`), `contracts/openapi/paths/identity.yaml`, `internal/platform/httpx/{problem.go,strict.go,recoverer.go,httpx_test.go}`, `internal/platform/auth/auth.go`, `internal/platform/httpx/health/handler.go`, `internal/modules/identity/adapters/http/handler.go`, `internal/bootstrap/bootstrap.go` (NotFound/MethodNotAllowed de chi), generados (`make gen`).
- Criterios de aceptación: spec §7 tabla de campos y de códigos; `httpx.Error` + `WriteError`; 400/401/404/405/500/503 existentes devuelven su `code`, `instance` y `request_id`; 5xx sin `detail` interno; `validation_failed` con `errors[]`; 429 documentado en el contrato. `trace_id` se rellena si hay span (el test usa un span de prueba con el SDK de OTel en memoria).
- Tests a ejecutar: `go test ./internal/platform/httpx/... ./internal/bootstrap/... ./internal/modules/identity/...`; `pnpm -C web test`
- ¿Cambia contrato / migración / ADR?: contrato (compatible: solo añade campos)
- Paralelizable con: T1, T3a

## T3a · Rol `omni_app`, usuario de aplicación y `testdb`  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `migrations/<ts>_create_app_role.sql`, `scripts/db/create-app-user.sh`, `Makefile` (`db-app-user`), `internal/platform/testdb/testdb.go` (`AppPool`), tests de integración existentes (pasan a `AppPool`), `internal/platform/tx/privileges_integration_test.go`.
- Criterios de aceptación: plan §5 (migración con `REVOKE` sobre `goose_db_version` y `Down` que revoca privilegios por defecto); script reaplicable; criterio 3 de la spec (usuario sin dueño, sin `BYPASSRLS`, sin `CREATE`).
- Tests a ejecutar: `make test-int`
- ¿Cambia contrato / migración / ADR?: migración nueva
- Paralelizable con: T1, T2

## T3b · Dos conexiones de BD en config, `cmd`, compose y CI  [estado: done]
- Módulo dueño: platform
- Depende de: T3a
- Archivos probables: `internal/platform/config/{config.go,config_test.go}`, `cmd/omni/main.go`, `Makefile` (`dev`, `app-up`, `migrate`), `docker-compose.yml`, `.env.example`, `mise.toml` si fija variables, `.github/workflows/ci.yml` (e2e), `docs/guides/LOCAL_SETUP.md`.
- Criterios de aceptación: `config.Load(role)` valida por subcomando (`migrate` solo `MIGRATION_DATABASE_URL`; `api`/`worker` `DATABASE_URL`; `all` ambas) con mensajes claros; `VALKEY_URL` y `RATE_LIMIT_KEY` obligatorias con `APP_ENV=production`; `TRUSTED_PROXIES` validado; `make dev`, `make app-up` y el E2E del CI funcionan creando `omni_api` solo con el script.
- Tests a ejecutar: `go test ./internal/platform/config/... ./cmd/omni/...`; E2E (CI)
- ¿Cambia contrato / migración / ADR?: configuración (rompe entornos locales, documentado en LOCAL_SETUP)
- Paralelizable con: T4, T11, T12 (no con tareas que toquen `cmd/omni/main.go`)

## T4 · `platform/tenancy` y `platform/tx`  [estado: done]
- Módulo dueño: platform
- Depende de: T3a
- Archivos probables: `internal/platform/tenancy/{tenancy.go,tenancy_test.go}`, `internal/platform/tx/{tx.go,tx_test.go,tx_integration_test.go}`.
- Criterios de aceptación: plan §6. Sin empresa ⇒ `ErrNoTenant` sin consultar; anidado con misma empresa reutiliza la transacción; empresa distinta ⇒ `ErrTenantMismatch`; mezclar con `WithoutTenant` ⇒ `ErrScopeMismatch`; `uuid.Nil` ⇒ `ErrNoTenant`; `tx.Scope` devuelve el ámbito real; rollback con `context.WithoutCancel`; `From` sin transacción ⇒ `ErrNoTx`; error o panic en `fn` ⇒ rollback; `reason` en span y log.
- Tests a ejecutar: `go test ./internal/platform/tenancy/... ./internal/platform/tx/...`; `go test -tags=integration ./internal/platform/tx/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T6, T11, T12

## T5 · RLS probada y test de esquema  [estado: done]
- Módulo dueño: platform
- Depende de: T4
- Archivos probables: `internal/platform/tx/{rls_integration_test.go,schema_integration_test.go}`, `.claude/skills/db-migration/SKILL.md`.
- Criterios de aceptación: plan §7; criterios 1, 2 y 4 de la spec §12. El test de esquema exige políticas con `app.tenant_id` en `USING` y `WITH CHECK` y rechaza vistas sin `security_invoker` y funciones `SECURITY DEFINER`; se autoverifica con objetos malos temporales. La skill `/db-migration` lleva la plantilla RLS exacta.
- Tests a ejecutar: `go test -race -tags=integration ./internal/platform/tx/...` (skill `/concurrency-test` para el pool de una conexión)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T6, T11, T12

## T6 · `platform/observability`: OTel, logs con traza y HTTP  [estado: done]
- Módulo dueño: platform
- Depende de: T2, T3b (orden en `bootstrap.go` y `main.go`)
- Archivos probables: `internal/platform/observability/{observability.go,observability_test.go}`, `internal/platform/logging/{logging.go,logging_test.go}`, `internal/platform/config/config.go` (nada propio: usa `OTEL_*` estándar), `internal/bootstrap/bootstrap.go`, `cmd/omni/main.go` (setup y shutdown), `go.mod`.
- Criterios de aceptación: plan §8. Sin endpoint OTLP ⇒ no-op sin errores; con endpoint ⇒ spans y métricas exportados; span HTTP nombrado por patrón de ruta y métricas con `http.route` = patrón (`unmatched` en 404); sin `baggage` entrante; `/healthz` y `/readyz` sin spans; logs con `trace_id`/`span_id`; shutdown vacía los buffers en ≤ 5 s.
- Tests a ejecutar: `go test ./internal/platform/observability/... ./internal/platform/logging/... ./internal/bootstrap/...` (exportadores en memoria `tracetest` y `metricdata`); comprobación manual con `make infra-up-obs` + `make dev` (criterio 10 de la spec, captura en el PR).
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T4, T5, T11, T12

## T7 · Instrumentación de PostgreSQL  [estado: done]
- Módulo dueño: platform
- Depende de: T6
- Archivos probables: `internal/platform/db/{db.go,db_integration_test.go}`, `go.mod`.
- Criterios de aceptación: `otelpgx` sin parámetros de consulta; métricas del pool registradas; un test de integración ve el span de una consulta hijo del span del test.
- Tests a ejecutar: `go test -tags=integration ./internal/platform/db/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T8

## T8 · River: migración y cliente  [estado: done]
- Módulo dueño: platform
- Depende de: T3b, T4
- Archivos probables: `internal/platform/jobs/{jobs.go,migrate.go,jobs_integration_test.go}`, `cmd/omni/main.go` (`migrate up/status` incluye River), `go.mod`.
- Criterios de aceptación: plan §9 (migración bajo `pg_advisory_xact_lock`, reaplicable; `omni_app` puede usar las tablas de River); `jobs.InsertTx` exige transacción (`ErrNoTx`) y copia a metadatos la empresa de `tx.Scope` (dentro de `WithoutTenant`, sin empresa); `jobs.CompleteTx` marca el job terminado en la transacción del efecto (test: rollback ⇒ el job sigue pendiente); rollback ⇒ 0 jobs, commit ⇒ 1 job.
- Tests a ejecutar: `go test -race -tags=integration ./internal/platform/jobs/...`
- ¿Cambia contrato / migración / ADR?: tablas de River (migración propia de River)
- Paralelizable con: T11, T12

## T9 · Subcomando `worker`, middleware de empresa y parada limpia  [estado: done]
- Módulo dueño: platform
- Depende de: T8, T6
- Archivos probables: `internal/platform/jobs/{middleware.go,worker_integration_test.go}`, `cmd/omni/main.go` (`worker`, `all` con `errgroup`), `internal/bootstrap/` (registro de workers vacío), `docker-compose.yml` (`omni-worker`), `Makefile`.
- Criterios de aceptación: el worker de prueba recibe la empresa en su `ctx` y puede abrir `tx.WithTenant`; spans de job (`otelriver`) que continúan la traza del que encoló; `worker` sin cliente HTTP; SIGTERM ⇒ termina en ≤ 10 s y los jobs no terminados vuelven a estar disponibles (criterio 6 de la spec).
- Tests a ejecutar: `go test -race -tags=integration ./internal/platform/jobs/... ./cmd/omni/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T11, T12

## T10 · Rate limit por IP con Valkey  [estado: done]
- Módulo dueño: platform
- Depende de: T2 (respuesta 429), T3b (config), T9 (orden en `main.go`)
- Archivos probables: `internal/platform/ratelimit/{ratelimit.go,ratelimit_integration_test.go}`, `internal/platform/httpx/{clientip.go,clientip_test.go,ratelimit.go,ratelimit_test.go}`, `internal/bootstrap/bootstrap.go`, `cmd/omni/main.go` (cliente Valkey), `go.mod`.
- Criterios de aceptación: plan §10; criterios 8 y 9 de la spec. Concurrencia: N peticiones simultáneas con límite L ⇒ exactamente L aceptadas; Valkey parado o sin responder ⇒ todo aceptado con < 150 ms añadidos y `omni.ratelimit.errors` sube; clave HMAC e IPv6 por /64; `X-Forwarded-For` ignorado sin `TRUSTED_PROXIES`; IP nunca en claro en Valkey ni en logs.
- Tests a ejecutar: `go test ./internal/platform/httpx/...`; `go test -race -tags=integration ./internal/platform/ratelimit/...`
- ¿Cambia contrato / migración / ADR?: no (el 429 se documenta en T2)
- Paralelizable con: T11, T12

## T11 · depguard: límites de módulos Go  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `.golangci.yml`, `.claude/skills/new-module/SKILL.md`, `internal/CLAUDE.md` (enlace a la regla).
- Criterios de aceptación: plan §11; `golangci-lint run ./...` en verde con el código actual; un import de prueba de `internal/modules/identity/app` desde otro paquete de `internal/modules` y uno de `internal/modules` desde `internal/platform` hacen fallar el lint (comprobado a mano y anotado en el PR; no queda en el repo).
- Tests a ejecutar: `golangci-lint run ./...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: todas

## T12 · Biome: límites entre features  [estado: done]
- Módulo dueño: web
- Depende de: —
- Archivos probables: `web/biome.json`, `docs/adr/0035-biome.md` (nota de la spec), `web/CLAUDE.md`.
- Criterios de aceptación: plan §11; `pnpm -C web lint` en verde; un import de `features/me/ui/MeCard` desde otra feature o desde `routes/` falla; un import de `../api/...` dentro de `features/*/ui/` falla (comprobado a mano, anotado en el PR).
- Tests a ejecutar: `pnpm -C web lint`
- ¿Cambia contrato / migración / ADR?: actualiza ADR-0035 (solo la spec donde se configura)
- Paralelizable con: todas

## Cierre  [estado: done]
Revisión (subagente reviewer) aplicada en el commit `fix(platform): address review findings for spec 0002`. Criterios de §12 con su test en la spec.
- `make check`, `make test-int`, `make test-race` y CI en verde.
- Marcar la spec como `Implemented` y los criterios de §12 con el test que los cubre.
- Informe según CLAUDE.md (resumen, archivos, decisiones, tests con resultado exacto, riesgos, pendientes).
