# 0002 · Plan técnico

Spec: [spec.md](spec.md) · ADRs: 0003, 0004, 0006, 0008, 0011, 0016, 0017, 0018, 0019, 0023, 0032, 0034, 0035 · Fecha: 2026-12-06

## 1. Enfoque

Piezas pequeñas e independientes dentro de `internal/platform`, en este orden: **id/clock → errores → roles de BD → tenancy/tx → RLS probada → observabilidad → jobs → rate limit → límites de módulos**. Cada pieza llega con sus tests y sin ningún uso de negocio inventado: los consumidores reales llegan en 0003, 0004 y 0010. Lo que no pida la spec queda fuera.

Conceptos nuevos (para Diego):
- **`context.Context`**: la "mochila" que viaja con cada petición en Go. Aquí lleva la empresa (`tenant_id`) y la transacción abierta, así ninguna función tiene que recibirlas como parámetro.
- **RLS (Row Level Security)**: reglas dentro de PostgreSQL que filtran filas por usuario o por una variable de sesión. Aunque el código olvide un `WHERE tenant_id = …`, la base de datos no devuelve filas de otra empresa.
- **GCRA**: algoritmo de rate limit equivalente a un "cubo de fichas": se rellenan a ritmo fijo y cada petición gasta una.

## 2. Dependencias nuevas (todas cubiertas por ADRs aceptadas)

| Dependencia | Para qué | ADR |
|---|---|---|
| `github.com/riverqueue/river`, `riverdriver/riverpgxv5`, `rivermigrate` | Jobs | 0016 |
| `github.com/riverqueue/rivercontrib/otelriver` | Spans y métricas de jobs | 0011, 0016 |
| `go.opentelemetry.io/otel` (sdk, sdk/metric, exporters OTLP gRPC de trazas y métricas) | Telemetría | 0011 |
| `go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp` | Spans/métricas HTTP (ya es indirecta) | 0011 |
| `github.com/exaring/otelpgx` | Spans de consultas y estadísticas del pool | 0011 |
| `github.com/redis/go-redis/v9` + `github.com/go-redis/redis_rate/v10` | Cliente Valkey y GCRA atómico (script Lua) | 0032 |
| `github.com/testcontainers/testcontainers-go/modules/valkey` (o `redis`) | Valkey en tests | — (solo tests) |

Versiones: la última estable al implementar, fijadas en `go.mod`. **Verificar al implementar** (hechos no comprobados al escribir el plan): API exacta de `rivermigrate` (`New` devuelve error desde v0.12; existe `MigrateTx`), opciones de `otelriver`, y si `noRestrictedImports` de Biome admite `patterns` con globs (si no, se usan `paths` por feature).

## 3. Estructura de paquetes

```text
internal/platform/
  id/             New() uuid.UUID (panic solo si falla crypto/rand, que en Go ≥1.24 no devuelve error), Parse(string), Generator + Fixed para tests
  clock/          Clock interface { Now() time.Time }, System, Fixed
  tenancy/        WithTenantID(ctx, uuid) ctx · TenantID(ctx) (uuid, bool) · ErrNoTenant
  tx/             Runner{pool}: WithTenant(ctx, fn) · WithoutTenant(ctx, reason, fn) · From(ctx) (pgx.Tx, error) · ErrNoTx, ErrTenantMismatch, ErrScopeMismatch
  db/             Open(ctx, url, opts) añade el tracer de otelpgx; RecordPoolStats
  httpx/          problem.go completo (Problem, Error tipado, códigos), clientip.go, middleware de rate limit
  observability/  Setup(ctx, cfg) → (Providers, shutdown) ; slog handler con trace_id/span_id ; middleware HTTP
  jobs/           Client (insert-only o con workers), InsertTx(ctx, args, opts), Migrate(ctx, pool), middleware de tenant, registro de workers
  ratelimit/      Limiter{redis_rate}, Policy{Name, PerMinute}, Allow(ctx, key) (Result, error)
  testdb/         New / NewMigrated devuelven también AppPool (usuario de aplicación)
```

`platform` nunca importa `internal/modules/**` (regla depguard, §9).

## 4. Errores (T2)

- `contracts/openapi/schemas/problem.yaml`: añade `code` (requerido), `detail`, `instance` (requerido), `request_id` (requerido), `trace_id`, `errors[]` (`FieldError{field, code, detail?}`). Nuevo `components/responses/TooManyRequests` y referencia en `paths/identity.yaml`. Compatible: solo añade campos. `make gen` regenera Go y Orval.
- `httpx.Error{Status int; Code string; Detail string; Fields []FieldError; Err error}` implementa `error` y `Unwrap`. Constructores `httpx.NotFound()`, `httpx.Validation(fields...)`, etc. Los adapters HTTP de cada módulo traducen errores de dominio a `httpx.Error` (regla de `internal/CLAUDE.md`: el mapeo vive en el adapter).
- `httpx.WriteError(w, r, err)`: si `err` es `*httpx.Error` usa sus campos; cualquier otro error ⇒ `500 internal` y se registra el error. Rellena `instance` con `r.URL.Path`, `request_id` del ctx y `trace_id` de `trace.SpanContextFromContext`. En 5xx descarta `Detail`.
- `RequestErrorHandler` ⇒ `400 bad_request`; `ResponseErrorHandler` ⇒ `WriteError`; chi `NotFound`/`MethodNotAllowed` ⇒ `not_found`/`method_not_allowed`; `Recoverer` ⇒ `internal`. El 401 de `auth.Middleware` y el 503 de `/readyz` y de `/me` pasan a `WriteError`.
- `WriteProblem(w, status)` se elimina en el mismo PR: todas las llamadas pasan a `WriteError`.

## 5. Roles de BD y configuración (T3)

- **Migración nueva** `migrations/<ts>_create_app_role.sql` (`+goose Up`):
  ```sql
  DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'omni_app') THEN
      CREATE ROLE omni_app NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    END IF;
  END $$;
  GRANT USAGE ON SCHEMA public TO omni_app;
  GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO omni_app;
  GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO omni_app;
  ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO omni_app;
  ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO omni_app;
  REVOKE CREATE ON SCHEMA public FROM PUBLIC;
  ```
  Además `REVOKE ALL ON goose_db_version FROM omni_app` (la app no toca la tabla de versiones). `Down`: `ALTER DEFAULT PRIVILEGES … REVOKE`, revoca los permisos y `DROP ROLE IF EXISTS omni_app` (falla si tiene miembros; documentado). `ALTER DEFAULT PRIVILEGES` sin `FOR ROLE` aplica al rol que ejecuta la migración = dueño: cubre las tablas de River y las futuras.
  - **Riesgo:** el rol es global al clúster. Dos bases (`omni` y `omni_test`) en el mismo servidor comparten `omni_app`: el `IF NOT EXISTS` lo hace inocuo.
- **Desarrollo:** `omni_app` no existe hasta que corre la migración, así que el usuario con login no puede crearse en `infrastructure/postgres/init/`. Se añade **`scripts/db/create-app-user.sh`** idempotente (crea `omni_api` con contraseña de desarrollo `omni_api`, `NOSUPERUSER NOBYPASSRLS`, y lo hace miembro de `omni_app`), invocado por `make db-app-user`. `make dev` ejecuta `omni migrate up` → `make db-app-user` → `omni all`. La migración no conoce a ningún usuario con login.
- **Config:** validación según el subcomando (`config.Load(role)`): `migrate` solo exige `MIGRATION_DATABASE_URL`; `api`/`worker`, `DATABASE_URL`; `all`, las dos. `MIGRATION_DATABASE_URL`, `VALKEY_URL` (obligatoria con `APP_ENV=production`), `RATE_LIMIT_IP_PER_MINUTE`, `TRUSTED_PROXIES` (CIDRs, se valida al cargar). `.env.example` y `mise.toml` actualizados.
- **`cmd/omni`:** `migrate` abre solo el pool del dueño; `all` abre el del dueño para migrar, lo cierra y abre el de aplicación; `api` y `worker` solo el de aplicación.
- **Compose `--profile app`:** `omni-migrate` con la URL del dueño; `omni` y `omni-worker` (nuevo, `command: ["worker"]`) con la de aplicación. La imagen distroless no tiene shell, así que el usuario de aplicación lo crea `make app-up` en tres pasos: `compose up omni-migrate` → `make db-app-user` → `compose up -d omni omni-worker`.
- **CI e2e:** `omni migrate up` con la URL del dueño → `make db-app-user` → `omni all` con ambas URLs. Una sola vía para crear `omni_api`: el script.
- **`testdb`:** `NewMigrated` aplica migraciones con el dueño, crea `omni_api` miembro de `omni_app` y devuelve `AppPool`. Los tests existentes de repositorios pasan a usar `AppPool`.

## 6. Tenancy y transacciones (T4)

```go
// tenancy
func WithTenantID(ctx context.Context, id uuid.UUID) context.Context
func TenantID(ctx context.Context) (uuid.UUID, bool)

// tx
type Runner struct{ pool *pgxpool.Pool; logger *slog.Logger }
func (r Runner) WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
func (r Runner) WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
func From(ctx context.Context) (pgx.Tx, error)
```
- `WithTenant`: lee la empresa del ctx (si falta o es `uuid.Nil` ⇒ `tenancy.ErrNoTenant`, sin abrir nada). Si el ctx ya trae transacción: misma empresa ⇒ ejecuta `fn` con el mismo ctx; otra ⇒ `ErrTenantMismatch`; transacción global ⇒ `ErrScopeMismatch`. Si no: `pool.BeginTx`, `SELECT set_config('app.tenant_id', $1, true)`, `fn(ctxConTx)`, commit o rollback. Un `panic` en `fn` hace rollback y se repropaga (lo recoge `Recoverer`).
- `WithoutTenant`: igual sin `set_config`; `reason` como atributo `omni.tx.reason` del span y log `debug`.
- Rollback con `context.WithoutCancel(ctx)` y timeout de 2 s, para que un ctx cancelado no deje la conexión a medias.
- `tx.Scope(ctx) (tenantID uuid.UUID, inTx, global bool)` expone el ámbito de la transacción actual (lo usa `jobs.InsertTx`).
- La transacción viaja en el ctx con una clave privada; los repositorios hacen `q := sqlcgen.New(tx)` con el `pgx.Tx` de `tx.From`.
- Aislamiento `READ COMMITTED` (por defecto). Sin reintentos automáticos: los conflictos se resuelven con constraints y `version` (ADR-0022).
- `identity` no cambia: `users` es global y su repositorio sigue usando el pool (lecturas simples). Las specs con tablas con empresa usarán `tx`.

## 7. RLS probada (T5)

Integración en `internal/platform/tx/rls_integration_test.go` con `AppPool`:
- El test, como dueño, crea `rls_probe(id uuid PK, tenant_id uuid NOT NULL, v text)` con la plantilla de la spec §8 y concede permisos a `omni_app`; la borra al terminar. No es una migración.
- Casos: A ve solo A; sin empresa ⇒ 0 filas e `INSERT` falla; `UPDATE`/`DELETE` de filas de B desde A afectan 0 filas; `INSERT` con `tenant_id` de B desde A ⇒ error `42501` (violación de política).
- Pool con `MaxConns=1`: A → B → global en secuencia, cada una ve lo suyo (no hay fuga de `app.tenant_id`).
- `schema_integration_test.go`: consulta `pg_class`/`pg_attribute`/`pg_policies`/`pg_proc` de `public` y falla listando: tablas con columna `tenant_id` sin `relrowsecurity` o `relforcerowsecurity`; políticas cuyo `qual` o `with_check` no contienen `app.tenant_id`; vistas sin `security_invoker=true` (`reloptions`); funciones con `prosecdef`. Con un subtest que crea una tabla mala y comprueba que la detecta (el test se prueba a sí mismo).
- `privileges_integration_test.go`: `omni_api` no es dueño de tablas (`pg_tables.tableowner`), `rolbypassrls=false`, `rolsuper=false`, `CREATE TABLE x()` ⇒ `42501`.
- Skill `/db-migration`: plantilla RLS exacta con `NULLIF(...)`.

## 8. Observabilidad (T6, T7)

- `observability.Setup(ctx, Config{ServiceName, Version, Role, Env})`: recurso con `service.name`, `service.version`, `deployment.environment.name`, `omni.role`. Si `OTEL_EXPORTER_OTLP_ENDPOINT` (o los específicos de trazas/métricas) no está, proveedores no-op y `shutdown` vacío. Si está: `TracerProvider` con `BatchSpanProcessor` y exportador OTLP gRPC; `MeterProvider` con `PeriodicReader` (60 s) y exportador OTLP gRPC; propagador W3C `traceparent` solo (sin `baggage`: no se acepta de clientes públicos). Muestreo `ParentBased(AlwaysOn)` (configurable con `OTEL_TRACES_SAMPLER` estándar). `shutdown` con timeout de 5 s al parar.
- Logs: `logging.New` envuelve el `JSONHandler` en un handler que añade `trace_id` y `span_id` si el ctx tiene span válido. Todas las llamadas ya usan `…Context(ctx, …)`.
- HTTP: `otelhttp.NewMiddleware` en el router con `WithSpanNameFormatter` que usa `chi.RouteContext(r.Context()).RoutePattern()` tras el enrutado (se fija el nombre al final con `trace.SpanFromContext(ctx).SetName`) para no crear spans con ids en el nombre. Métricas HTTP estándar de `otelhttp`: renombrar el span no cambia las etiquetas de métricas, así que tras enrutar se añade `http.route` = `RoutePattern()` con `otelhttp.LabelerFromContext`; si no hay ruta (404) el valor es fijo (`unmatched`), nunca la URL real. `/healthz` y `/readyz` excluidos con `WithFilter`.
- BD (T7): `db.Open` configura `otelpgx.NewTracer(otelpgx.WithIncludeQueryParameters(false))` (por defecto ya no incluye parámetros; se fija explícito) y `otelpgx.RecordStats(pool)` para métricas del pool.
- Orden de middlewares: `RequestID → otelhttp → AccessLog → Recoverer → RateLimit → auth → handlers`. El access log lleva así `trace_id`.

## 9. Jobs (T8, T9)

- **Migración de River** en `platform/jobs.Migrate(ctx, ownerPool)`: abre una transacción, toma `pg_advisory_xact_lock(<clave fija omni_river>)` y ejecuta `rivermigrate.New(riverpgxv5.New(pool), nil)` → `MigrateTx(ctx, tx, DirectionUp, nil)`. `omni migrate up` = goose y luego River. `migrate status` muestra también la versión de River.
- **Cliente:** `jobs.New(pool, Config{Workers *river.Workers, Queues map[string]river.QueueConfig})`. En `api` se construye **sin** `Queues` (River lo permite: cliente solo de inserción). En `worker` y `all`, con `Queues{"default": {MaxWorkers: 10}}` y `Start/Stop`.
- **`jobs.InsertTx(ctx, client, args, opts)`**: toma el `pgx.Tx` con `tx.From(ctx)` (sin transacción ⇒ `tx.ErrNoTx`: encolar fuera de una transacción está prohibido por regla) y toma la empresa de **`tx.Scope(ctx)`**, no del ctx suelto: dentro de `WithoutTenant` el job no lleva empresa aunque el ctx la tenga. La añade como `{"tenant_id": …}` en `InsertOpts.Metadata`, fusionada con los metadatos que use `otelriver` (**verificar** cómo los usa).
- **`jobs.CompleteTx(ctx, job)`**: envoltorio de `river.JobCompleteTx` con el `pgx.Tx` de `tx.From`, para marcar el job terminado en la misma transacción que su efecto (spec §6).
- **Middleware de trabajo** (`rivertype.WorkerMiddleware`): lee `tenant_id` de los metadatos y hace `tenancy.WithTenantID` antes de `Work`; `otelriver` para spans y métricas (continúa la traza del que encoló, guardando el `traceparent` en metadatos).
- **`omni worker`**: nuevo subcomando (ADR-0019). `all` arranca API y River en el mismo proceso con `errgroup`. Parada: `client.Stop(ctx)` con 10 s; si vence, `StopAndCancel`.
- Registro de workers: `bootstrap` reúne los `river.Workers` de cada módulo (hoy ninguno; el registro vacío es válido). Los tests usan un worker de prueba definido en `_test.go`.
- Sin panel web de River ni cola distinta de `default`.

## 10. Rate limit (T10)

- Cliente Valkey con `DialTimeout`/`ReadTimeout`/`WriteTimeout` de 100 ms y `Allow` con `context.WithTimeout` de 100 ms: si Valkey no responde, la petición no espera segundos. Test con Valkey parado que mide la latencia añadida (< 150 ms).
- `ratelimit.New(redisClient)` con `redis_rate.NewLimiter`; `Policy{Name: "ip", Limit: redis_rate.PerMinute(n)}` (ráfaga = n).
- Clave Valkey: `rl:{policy}:{hex(HMAC-SHA256(clave, ip))[:32]}`. `clave` viene de `RATE_LIMIT_KEY` (obligatoria en producción, igual en todas las réplicas; en desarrollo se genera al arrancar). IPv6 se normaliza a su prefijo /64 antes del HMAC.
- `httpx.ClientIP(r, trusted []netip.Prefix)`: si `RemoteAddr` no está en `trusted`, devuelve `RemoteAddr`. Si lo está, recorre `X-Forwarded-For` de derecha a izquierda y devuelve la primera IP que no esté en `trusted`.
- Middleware `httpx.RateLimit(limiter, policy, trusted)` montado solo en el grupo `/api/v1`. Respuesta 429 con `Retry-After` = `ceil(res.RetryAfter)` y `code: rate_limited`. Cabeceras `RateLimit-Limit`/`RateLimit-Remaining` **no** (no pedidas).
- Error de Valkey ⇒ deja pasar, contador `omni.ratelimit.errors`, log `warn` muestreado (como máximo 1/min por proceso con un `atomic` de último aviso).
- Config: sin `VALKEY_URL` en dev/test ⇒ middleware no se monta y un `warn` al arrancar; en producción la carga de config falla.

## 11. Límites de módulos (T11, T12)

**Go (`.golangci.yml`, depguard v2, modo `lax`):**
- `platform-no-modules`: `files: ["**/internal/platform/**"]`, deny `github.com/Olmedo1996/omni/internal/modules` y `github.com/Olmedo1996/omni/internal/bootstrap`.
- `domain-pure`: `files: ["**/internal/modules/*/domain/**"]`, deny `github.com/jackc/pgx`, `net/http`, `github.com/go-chi`, `github.com/riverqueue`, `github.com/Olmedo1996/omni/internal/platform` con allow `…/platform/id`, `…/platform/clock` (en depguard gana la coincidencia más específica — **verificar**; si no, se lista cada paquete de plataforma prohibido).
- **Un bloque por módulo** (hoy `identity`): `files: ["**/internal/modules/**", "!**/internal/modules/identity/**"]`, deny `…/modules/identity/domain`, `…/app`, `…/adapters`; y `files: ["**/internal/modules/identity/app/**"]`, deny `…/modules/identity/adapters`. Los globs negados de `files` hacen que el bloque sea genérico salvo el nombre.
- Skill `/new-module` paso 4: plantilla exacta del bloque a copiar.

**Web (`web/biome.json`, `overrides`):**
- Para `apps/dashboard/src/**`: `noRestrictedImports` prohíbe imports que coincidan con `**/features/*/*` (cualquier cosa más profunda que la raíz de una feature) ⇒ solo se importa `features/<x>` (su `index.ts`). Los imports internos de una feature (`./`, `../api/…`) no contienen `features/` y siguen permitidos.
- Para `apps/dashboard/src/features/*/ui/**`: prohíbe `../api/*`, `../containers/*` y `@omni/api-client` (la UI es presentacional, ADR-0023).
- Nivel `error`. ADR-0035: "Se configura en la spec 0006" → "en la spec 0002".

## 12. Riesgos y mitigación

| Riesgo | Mitigación |
|---|---|
| Entornos locales existentes rompen al exigir dos URLs | `make db-app-user` idempotente + nota en `LOCAL_SETUP.md` + mensaje de error claro de config |
| `omni_app` global al clúster; `Down` no puede borrarlo si tiene miembros | `IF NOT EXISTS`; `Down` documentado; nunca se borra en producción |
| `set_config` olvidado ⇒ cero filas (no fuga) | Falla cerrado por diseño; tests de RLS |
| Fuga de `app.tenant_id` entre conexiones | `is_local=true` + test con pool de 1 conexión |
| Spans/métricas con cardinalidad alta | Patrón de ruta, sin ids en etiquetas; revisado en tests de `httpx` |
| Rate limit falseado con `X-Forwarded-For` | Solo con `TRUSTED_PROXIES`; test |
| Encolar fuera de transacción | `jobs.InsertTx` exige `tx.From` |
| Red dentro de transacción | Ninguno de estos helpers la hace; revisión del `reviewer` en cada spec |

## 13. Plan de tests

Ver spec §11; mapeo de cada criterio a su tarea y test en [tasks.md](tasks.md). Ejecutar al final: `make check`, `make test-int`, `make test-race`, E2E del CI.
