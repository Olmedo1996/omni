# 0002 · Fundación de plataforma

**Estado:** Implemented (2026-12-06; aprobada por Diego el 2026-12-06) · **Módulo dueño:** platform (con `web` para los límites de features) · **Fecha:** 2026-12-06

> Primera spec de la Fase 1 en el backlog de la [spec 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). Depende de la [0001](../0001-walking-skeleton/spec.md) (implementada). Resuelve el pendiente de la 0001: con un solo rol de BD dueño de las tablas, la RLS no protege nada.

## 1. Problema

El walking skeleton dejó un recorrido que funciona, pero sin las piezas que **todas** las specs siguientes dan por hechas:

- **Aislamiento entre empresas (tenants).** Todavía no hay forma estándar de abrir una transacción "en nombre de" una empresa, ni RLS. Además la app se conecta con el usuario dueño de las tablas, y PostgreSQL deja que el dueño se salte la RLS: cuando la 0004 cree las primeras tablas con `tenant_id`, la defensa en profundidad de ADR-0006 no existiría. Chatwoot filtra solo en el código de la aplicación ([chatwoot-platform-foundation.md](../../docs/research/chatwoot-platform-foundation.md)); un olvido expone datos de otra cuenta.
- **Errores.** El problem+json actual solo tiene `type`, `title` y `status`: el frontend no puede traducir un error ni marcar el campo que falla, y soporte no puede cruzar un error con su traza.
- **Observabilidad.** Solo hay logs. Sin trazas ni métricas no se puede ver por qué algo es lento ni medir colas (ADR-0011).
- **Jobs.** No hay cola. La 0010 (ingesta) y las siguientes necesitan encolar trabajo **dentro de la misma transacción** que el cambio (ADR-0008, ADR-0016); Chatwoot encola fuera de la transacción y pierde eventos si el proceso cae.
- **Abuso.** Nada limita cuántas peticiones hace una IP.
- **Límites de módulos.** Nada impide que un módulo importe el interior de otro (Go) ni que una feature importe el interior de otra (web). Sin una comprobación automática, la arquitectura modular se degrada en silencio.

## 2. Objetivos / No objetivos

### Objetivos
- `platform/tenancy` + `platform/tx`: transacción con la empresa fijada (`tx.WithTenant`) y transacción global explícita y registrada (`tx.WithoutTenant`).
- RLS real: usuario de BD de la aplicación **sin** permisos de dueño, `FORCE ROW LEVEL SECURITY`, y una comprobación automática de que toda tabla con `tenant_id` la tiene.
- `platform/id` completo y `platform/clock`.
- problem+json completo: `code`, `detail`, `instance`, `request_id`, `trace_id` y `errors` por campo.
- `platform/observability`: trazas y métricas OpenTelemetry (HTTP, BD, jobs) y `trace_id`/`span_id` en cada log.
- `platform/jobs`: River con `InsertTx`, migraciones de River en `omni migrate`, subcomando `worker`, y jobs que llevan su empresa.
- `platform/ratelimit`: límite general por IP con contadores en Valkey, reutilizable por specs posteriores.
- Límites de módulos en CI: depguard (Go) y `noRestrictedImports` de Biome (web).

### No objetivos (van en la spec indicada)
- Tablas `tenants` y `memberships`, y el middleware que fija la empresa desde la sesión → 0004. Esta spec deja la pieza que ese middleware usará.
- Límites estrictos de login, recuperación de contraseña y registro; quitar `DevAuthenticator` → 0003.
- Rate limit por empresa, por token o por conexión → la spec que lo necesite (0010 para conexiones); aquí solo queda la pieza reutilizable.
- Suite de aislamiento completa (API, caché, realtime) → 0005.
- Sentry y GlitchTip → 0034 (`self-hosted-production`).
- Panel web de River y pantalla de jobs descartados → 0017.
- Colas por tipo (`ingest`, `outbound_<provider>`…) → cada spec añade la suya.
- Tipos de ID distintos por entidad (`UserID`, `TenantID`…) → se revisa cuando haya varias entidades.
- `ingest` y `realtime` como subcomandos → 0010 y 0013.

## 3. Actores, tenant y permisos

- **Desarrollador** y **CI**: usan las piezas de plataforma y el CI comprueba los límites.
- **Operador** de una instalación (SaaS o self-hosted): crea los dos usuarios de BD y configura las variables (§13).
- **Proceso de la aplicación** (`api`, `worker`, `all`): se conecta a PostgreSQL con el **usuario de aplicación** (miembro de `omni_app`), que no es dueño de ninguna tabla, no es superusuario y no tiene `BYPASSRLS`.
- **Proceso de migraciones** (`migrate`, y `all` en su paso de migración): se conecta con el **usuario dueño** de las tablas.
- **Empresa (tenant):** esta spec no crea datos de negocio. Define cómo se fija la empresa en una transacción: el identificador sale siempre de un contexto validado (sesión en la 0004, argumentos del job encolado por código que ya lo validó), **nunca** del cuerpo de una petición.
- **Visitante anónimo:** sujeto al rate limit por IP como cualquiera.

## 4. Flujos

### Principal · transacción de una empresa
1. Código validado (middleware de sesión en la 0004, o el helper de jobs) guarda la empresa en el `context` con `tenancy.WithTenantID`.
2. Un caso de uso llama a `tx.WithTenant(ctx, fn)`. Se abre una transacción, se ejecuta `SELECT set_config('app.tenant_id', $1, true)` (equivalente a `SET LOCAL`: solo vive en esa transacción) y se llama a `fn` con un `ctx` que lleva la transacción.
3. Los repositorios toman la transacción del `ctx` (`tx.From(ctx)`). Las políticas RLS filtran por `app.tenant_id`.
4. Si `fn` encola un job con `jobs.InsertTx`, el job se guarda en la misma transacción.
5. `fn` devuelve `nil` → commit; error o panic → rollback (y el job no existe).

### Principal · transacción global
`tx.WithoutTenant(ctx, reason, fn)` abre una transacción sin `app.tenant_id` para tablas globales (`users`) y tareas de sistema. Registra `reason` (texto fijo del código, p. ej. `"identity.ensure_dev_user"`) en un log de nivel debug y como atributo del span. Con RLS, esa transacción **no ve ninguna fila** de tablas con empresa.

### Principal · job con empresa
1. Dentro de `tx.WithTenant`, el caso de uso llama a `jobs.InsertTx(ctx, args)`. El helper copia la empresa del `ctx` a los metadatos del job.
2. El proceso `worker` (o `all`) toma el job. El middleware de jobs lee la empresa de los metadatos y la pone en el `ctx`; el worker usa `tx.WithTenant` como cualquier caso de uso.

### Principal · error de la API
Cualquier error que llega al borde HTTP sale como problem+json con `code`, `request_id` y `trace_id`. Los errores 5xx nunca exponen el mensaje interno.

### Alternativos y de fallo
- **`tx.WithTenant` sin empresa en el `ctx`:** devuelve `tenancy.ErrNoTenant` sin abrir transacción ni tocar la BD.
- **`tx.WithTenant` anidado:** reutiliza la transacción exterior si la empresa coincide; si no coincide, devuelve `tx.ErrTenantMismatch`. `tx.WithoutTenant` dentro de `tx.WithTenant` (o al revés) devuelve error: no se mezclan.
- **Consulta con empresa sin transacción:** `tx.From(ctx)` sin transacción devuelve `tx.ErrNoTx`; un repositorio no puede consultar tablas con empresa "por fuera".
- **Olvido de RLS en una tabla nueva:** el test de esquema falla en CI (§11).
- **PostgreSQL caído:** igual que hoy (`/readyz` 503, peticiones 503 problem+json con `code: service_unavailable`).
- **Valkey caído o lento:** cada consulta a Valkey tiene un límite de 100 ms; si falla o vence, el rate limit deja pasar la petición (*fail-open*), registra un aviso como máximo una vez por minuto y suma la métrica `omni.ratelimit.errors`. `/readyz` no depende de Valkey (no es fuente de verdad, ADR-0032).
- **Destino OTel no configurado o caído:** sin `OTEL_EXPORTER_OTLP_ENDPOINT` no se exporta nada (proveedores no-op). Si el destino cae, el exportador descarta en segundo plano: la petición nunca espera a la telemetría.
- **Job que falla:** River reintenta con backoff; al agotar reintentos queda `discarded`. Un panic en un worker se recupera y cuenta como error.
- **Señal de parada en `worker`/`all`:** River deja de tomar jobs y espera a los que están en curso hasta 10 s; luego los cancela (vuelven a la cola).
- **Migración de River sobre una BD que ya la tiene:** no hace nada (idempotente).

## 5. Reglas de negocio e invariantes

- **La empresa nunca viene del payload.** Solo `tenancy.WithTenantID` la pone en el `ctx`, y solo la llaman el middleware de sesión (0004) y el middleware de jobs.
- **Fallo cerrado.** Sin `app.tenant_id`, una tabla con RLS devuelve cero filas y rechaza inserciones (`WITH CHECK`).
- **Toda tabla con columna `tenant_id`** tiene `ENABLE` y `FORCE ROW LEVEL SECURITY` y al menos una política cuyas condiciones `USING` y `WITH CHECK` usan `app.tenant_id`. Lo comprueba un test (§11).
- **Sin atajos que se salten la RLS:** en `public` no hay vistas sin `security_invoker = true` ni funciones `SECURITY DEFINER` (ambas se ejecutan con los permisos del dueño, que se salta la RLS). Lo comprueba el mismo test.
- **`tx.WithTenant` rechaza `uuid.Nil`** como empresa.
- **El usuario de aplicación** no es dueño de tablas, no es superusuario, no tiene `BYPASSRLS` y no puede ejecutar DDL. Lo comprueba un test y lo comprobará `omni config check` (0034).
- **Nada de red dentro de una transacción** (regla de CLAUDE.md): `tx.WithTenant` no lo puede impedir, pero los helpers de esta spec no hacen llamadas de red dentro (`jobs.InsertTx` escribe en PostgreSQL).
- **IDs:** toda clave primaria es UUIDv7 generada en Go con `id.New()` (ADR-0018).
- **Hora:** el código de dominio y de casos de uso obtiene la hora de `clock.Clock`, no de `time.Now()`.
- **`code` de error es estable:** una vez publicado no cambia de significado. El frontend traduce por `code`, nunca por `title` ni `detail`.

## 6. Concurrencia e idempotencia

- **`app.tenant_id` no se filtra entre peticiones** aunque las conexiones se reutilicen del pool: `set_config(..., true)` vive solo en la transacción. Test: con un pool de **una** conexión, una transacción de la empresa A seguida de una de la empresa B y de una sin empresa ven, cada una, solo lo suyo.
- **Encolado atómico:** el job y el cambio de negocio se confirman o se descartan juntos (`InsertTx` en la transacción de `tx.WithTenant`). Test de integración: rollback ⇒ cero jobs; commit ⇒ un job.
- **Job ejecutado dos veces:** River garantiza "al menos una vez". Para que un job con efectos en la BD no los duplique, la pieza expone `jobs.CompleteTx`, que marca el job como terminado **en la misma transacción** que su efecto (ADR-0008).
- **Jobs únicos:** la pieza expone las opciones de unicidad de River (`UniqueOpts`) para que las specs que necesiten "un job por clave" las usen; esta spec no define jobs de negocio.
- **Rate limit entre réplicas:** el contador vive en Valkey y se actualiza con una operación atómica (script Lua), así que varias réplicas comparten el mismo límite. Test de concurrencia: N peticiones simultáneas de la misma IP con límite L ⇒ exactamente L aceptadas.
- **Migraciones concurrentes:** las de goose ya toman un bloqueo (0001); las de River se ejecutan en una transacción con su propio bloqueo (`pg_advisory_xact_lock`), así que dos `migrate` simultáneos tampoco las aplican dos veces.

## 7. Contratos

### API (OpenAPI)
Sin endpoints nuevos. Cambia el esquema `Problem` (`contracts/openapi/schemas/problem.yaml`), de forma **compatible** (solo añade campos):

| Campo | Tipo | Siempre | Descripción |
|---|---|---|---|
| `type` | string | sí | `about:blank` (sin cambio). |
| `title` | string | sí | Texto estándar del estado HTTP (sin cambio). |
| `status` | integer | sí | Código HTTP (sin cambio). |
| `code` | string | sí | Código estable en `snake_case` (tabla abajo). |
| `detail` | string | no | Explicación para personas, en inglés. Nunca en 5xx. |
| `instance` | string | sí | Ruta de la petición sin query string (`/api/v1/me`). |
| `request_id` | string | sí | El de `X-Request-Id`. |
| `trace_id` | string | no | Id de traza W3C si hay traza activa. |
| `errors` | array | no | Solo en `validation_failed`: `[{ "field": "email", "code": "invalid_format", "detail": "..." }]`, con `field` en notación de punto. |

Códigos genéricos que define esta spec (cada spec puede añadir los suyos, con prefijo de módulo, p. ej. `identity.email_taken`):

| `code` | HTTP | Cuándo |
|---|---|---|
| `bad_request` | 400 | Petición mal formada (JSON inválido, parámetro con tipo erróneo). |
| `validation_failed` | 422 | Campos con valores no válidos (con `errors`). |
| `unauthorized` | 401 | Sin sesión válida. |
| `forbidden` | 403 | Sin permiso. |
| `not_found` | 404 | No existe **o no es de tu empresa** (nunca se distingue, para no filtrar existencia). |
| `method_not_allowed` | 405 | Método no admitido. |
| `conflict` | 409 | Conflicto de estado o de versión. |
| `rate_limited` | 429 | Límite superado (con cabecera `Retry-After` en segundos). |
| `internal` | 500 | Error inesperado. |
| `service_unavailable` | 503 | Dependencia caída (BD). |

- Respuesta común `TooManyRequests` (429) en `components/responses`, referenciada por todas las operaciones de `/api/v1`. `/healthz` y `/readyz` no tienen rate limit.
- El cliente Orval se regenera; el frontend no necesita cambios funcionales.

### Eventos
Ninguno (de dominio ni realtime). Formato de metadatos de job: `{"tenant_id": "<uuid>"}` cuando el job es de una empresa; ausente en jobs de sistema.

### Configuración (variables de entorno)
| Variable | Uso | Por defecto |
|---|---|---|
| `DATABASE_URL` | Usuario de **aplicación** (`api`, `worker`, `all`). | obligatoria |
| `MIGRATION_DATABASE_URL` | Usuario **dueño** (`migrate`, paso de migración de `all`). | obligatoria para `migrate` y `all` |
| `VALKEY_URL` | Contadores del rate limit. | sin valor ⇒ rate limit desactivado con aviso en el arranque; obligatoria si `APP_ENV=production` |
| `RATE_LIMIT_IP_PER_MINUTE` | Límite general por IP. | `1200` (`0` lo desactiva) |
| `RATE_LIMIT_KEY` | Clave para el HMAC de la IP en Valkey (igual en todas las réplicas). | obligatoria con `APP_ENV=production`; en desarrollo se genera al arrancar |
| `TRUSTED_PROXIES` | CIDRs de proxies de confianza para leer `X-Forwarded-For`. | vacío ⇒ se usa la IP de la conexión |
| `OTEL_EXPORTER_OTLP_ENDPOINT` y demás `OTEL_*` estándar | Destino de trazas y métricas. | sin valor ⇒ no se exporta |
| `OTEL_SERVICE_NAME` | Nombre del servicio. | `omni` (el rol va como atributo `omni.role`) |

## 8. Datos

### Roles de PostgreSQL
- **Rol de grupo `omni_app`** (`NOLOGIN`), creado por una migración de forma idempotente. Recibe `USAGE` en el esquema, `SELECT, INSERT, UPDATE, DELETE` en las tablas y `USAGE, SELECT` en secuencias, también por `ALTER DEFAULT PRIVILEGES` para las tablas futuras del dueño. Sin `CREATE` en el esquema.
- **Usuario de aplicación** (en desarrollo `omni_api`): `LOGIN`, miembro de `omni_app`, `NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB`. Lo crea el operador; en desarrollo, CI y Testcontainers, el script idempotente `scripts/db/create-app-user.sh` (`make db-app-user`) después de migrar, porque `omni_app` no existe antes. Su contraseña no va en ninguna migración.
- **Usuario dueño** (en desarrollo `omni`): dueño de las tablas; solo lo usan las migraciones.

### Convención RLS para tablas con empresa (la aplican las specs siguientes)
```sql
ALTER TABLE <t> ENABLE ROW LEVEL SECURITY;
ALTER TABLE <t> FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON <t>
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
```
`NULLIF(..., '')` evita el error de convertir una cadena vacía a `uuid`: sin empresa, la comparación es `NULL` y no pasa ninguna fila. La skill `/db-migration` se actualiza con esta plantilla.

### Tablas nuevas
- Tablas de River (las crea su migrador, versión fijada en el plan). Son de sistema, sin `tenant_id` ni RLS; `omni_app` necesita permisos sobre ellas.
- Ninguna tabla de negocio.

### Tablas existentes
- `users` sigue global, sin RLS. `omni_app` recibe permisos sobre ella.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.11.2-1416) | omni | Por qué cambia |
|---|---|---|---|
| Aislamiento por cuenta | `account_id` en cada tabla, filtrado solo en la app (`Current.account`) | `tenant_id` + filtrado en la app **y** RLS forzada con usuario sin privilegios | Un olvido en una consulta no expone otra empresa |
| Cola de jobs | Sidekiq sobre Redis, encolado tras el commit, prioridad estricta entre colas | River sobre PostgreSQL con `InsertTx` y concurrencia por cola | No se pierden eventos si el proceso cae; una cola baja no se queda sin atender |
| Rate limit | `rack-attack`: 3000 peticiones/min por IP + límites por acción sensible | Valkey: 1200/min por IP + pieza reutilizable para límites por acción (0003) | Mismo patrón; límite general más ajustado al tamaño del MVP |
| Formato de error | `{ error: … }` o `{ message: … }` según el controlador | RFC 9457 con `code` estable, `trace_id` y `errors` por campo | El frontend traduce por código; soporte cruza error y traza |
| Observabilidad | Sentry + Datadog (propietario, opcional) | OpenTelemetry estándar; Grafana LGTM en desarrollo | Sin lock-in; vale para SaaS y self-hosted |

Fuente: [chatwoot-platform-foundation.md](../../docs/research/chatwoot-platform-foundation.md).

## 9. UX

Sin pantallas nuevas. Efectos visibles para el desarrollador:
- `make infra-up-obs` + `make dev` ⇒ trazas y métricas visibles en Grafana (`http://localhost:3000`).
- El cliente Orval expone el `Problem` ampliado; los componentes de error de la 0006 traducirán por `code`.

## 10. Observabilidad y auditoría

- **Trazas:** span por petición HTTP (nombre = método + patrón de ruta de chi), spans de consultas PostgreSQL (sin parámetros, solo el texto SQL), spans de inserción y ejecución de jobs. Propagación W3C Trace Context: el `traceparent` entrante se acepta y un job hereda la traza de quien lo encoló.
- **Métricas** (etiquetas acotadas: nunca ids, emails ni IPs):
  - HTTP: duración y número de peticiones por método, patrón de ruta y estado (convenciones semánticas de OTel).
  - BD: conexiones del pool (en uso, libres, esperas).
  - Jobs: duración, resultado (`ok`, `error`, `discarded`) por cola y tipo de job.
  - Rate limit: `omni.ratelimit.rejected` por `policy` y `omni.ratelimit.errors`.
- **Logs:** cada línea dentro de una traza lleva `trace_id` y `span_id`. Los errores 5xx se registran con el error interno (sin contenido de mensajes, cuerpos ni secretos) y el `code`. `tx.WithoutTenant` registra su `reason`. La IP de un rechazo por rate limit no se registra en claro. La clave en Valkey es un HMAC de la IP con una clave del proceso; las IPv6 se agrupan por /64 (cambiar de dirección dentro del mismo bloque no salta el límite).
- **Propagación de traza desde fuera:** se acepta `traceparent` entrante para enlazar trazas, pero no `baggage` de clientes públicos.
- **Auditoría:** ninguna en esta spec.

## 11. Tests

- **Unitarios:**
  - `id`: `New()` devuelve versión 7 y valores crecientes; `Parse` acepta y rechaza.
  - `clock`: reloj fijo para tests.
  - `httpx`: cada error conocido → su `code`, estado y campos; 5xx sin `detail` interno; `errors` en validación; `trace_id` presente con traza activa; `Retry-After` en 429.
  - `ratelimit`: extracción de IP con y sin `TRUSTED_PROXIES` (un `X-Forwarded-For` falso de un cliente directo no cambia la IP); política desactivada con `0`.
  - `tenancy`/`tx`: sin empresa ⇒ `ErrNoTenant` sin tocar la BD; anidado con empresa distinta ⇒ `ErrTenantMismatch`.
- **Integración** (Testcontainers, `//go:build integration`, conectando como **usuario de aplicación**, no como dueño):
  - RLS con una tabla creada **solo por el test**: la empresa A no lee, no actualiza ni borra filas de B; insertar con `tenant_id` de B estando en A falla; sin empresa no se ve nada.
  - Pool de una conexión: A, luego B, luego sin empresa ⇒ ningún dato cruzado (§6).
  - **Test de esquema:** recorre `pg_class` / `pg_policies` y falla si alguna tabla con columna `tenant_id` no tiene `relrowsecurity` y `relforcerowsecurity`, si sus políticas no usan `app.tenant_id` en `USING` y `WITH CHECK`, o si hay vistas sin `security_invoker` o funciones `SECURITY DEFINER` en `public`. Pasa hoy (ninguna tabla) y protege a todas las specs siguientes.
  - **Test de privilegios:** el usuario de aplicación no es dueño de ninguna tabla, no tiene `BYPASSRLS` ni superusuario, y `CREATE TABLE` le falla.
  - River: migración idempotente; `InsertTx` + rollback ⇒ 0 jobs; commit ⇒ 1 job; un worker de prueba recibe la empresa del job en su `ctx`.
  - Rate limit contra Valkey real: con límite L, N peticiones concurrentes ⇒ exactamente L aceptadas; con Valkey parado ⇒ se acepta todo.
  - `omni migrate up` aplica goose y River y es reaplicable.
- **Concurrencia:** la del rate limit y la del pool de arriba (skill `/concurrency-test`).
- **Aislamiento de tenant:** los tests de RLS de arriba son la base que amplía la 0005.
- **Límites de módulos:** un paquete de prueba que viole una regla hace fallar `golangci-lint` (comprobado a mano en el PR, no se deja en el repo); en web, un import al interior de otra feature hace fallar `biome check` (ídem).
- **E2E:** el existente (`me.spec.ts`) sigue en verde con los dos usuarios de BD.

## 12. Criterios de aceptación

- [x] Dado el usuario de aplicación y una tabla con RLS, cuando una transacción de la empresa A consulta, entonces solo ve filas de A; sin empresa no ve ninguna; insertar una fila de B desde A falla.
- [x] Dada una tabla nueva con `tenant_id` sin `FORCE ROW LEVEL SECURITY`, cuando corre la integración en CI, entonces el test de esquema falla nombrando la tabla.
- [x] Dado el usuario de aplicación, entonces no es dueño de tablas, no tiene `BYPASSRLS` y no puede crear tablas.
- [x] Dada `tx.WithTenant` sin empresa en el `ctx`, entonces devuelve `ErrNoTenant` y no se ejecuta ninguna consulta.
- [x] Dado un `InsertTx` dentro de una transacción que hace rollback, entonces no queda ningún job; con commit queda uno, y su worker recibe la empresa.
- [x] Dado `omni worker` en marcha, cuando recibe SIGTERM, entonces termina en ≤ 10 s sin perder jobs (los no terminados vuelven a estar disponibles).
- [x] Dado cualquier error de `/api/v1`, entonces la respuesta es problem+json con `code`, `instance` y `request_id`, y con `trace_id` si hay traza; un 500 no incluye el error interno.
- [x] Dadas 1201 peticiones en un minuto desde la misma IP con el límite por defecto, entonces la 1201 recibe 429 `rate_limited` con `Retry-After`; `/healthz` nunca recibe 429.
- [x] Dado Valkey parado, cuando llegan peticiones, entonces se atienden y `/readyz` sigue en 200.
- [x] Dado `make infra-up-obs` y `make dev`, cuando llamo a `/api/v1/me`, entonces veo en Grafana la traza con el span HTTP y el de la consulta, y el log de la petición lleva el mismo `trace_id`.
- [x] Dado un import de `internal/modules/A/app` desde `internal/modules/B`, entonces `golangci-lint` falla. Dado un import de `features/a/ui/X` desde `features/b`, entonces `biome check` falla.
- [x] `make check`, `make test-int`, `make test-race` y el CI en verde.

### Qué test cubre cada criterio (implementación, 2026-12-06)

| # | Criterio | Cómo se verifica |
|---|---|---|
| 1 | RLS aísla empresas | `TestRLS_IsolatesTenants`, `TestRLS_NoLeakAcrossPooledConnection`, `TestConcurrent_RLSNoCrossTenantReads` (`internal/platform/tx`) |
| 2 | Tabla con `tenant_id` sin FORCE falla | `TestSchema_TenantTablesHaveForcedRLS` (se autoprueba con objetos mal hechos) |
| 3 | Usuario de aplicación sin poder de dueño | `TestAppUser_HasNoOwnerPrivileges` (también: sin acceso a las tablas de migraciones de goose y River) |
| 4 | `WithTenant` sin empresa | `TestWithTenant_WithoutTenantInContextNeverTouchesTheDatabase` |
| 5 | `InsertTx` con rollback/commit y empresa en el worker | `TestInsertTx_CommitRollbackAndTenant`, `TestWorker_GetsTenantAndTraceOfEnqueuer`, `TestInsertTx_TenantGuards` |
| 6 | SIGTERM ≤ 10 s sin perder jobs | `TestWorker_StopsOnSignal`, `TestStop_SignalLetsRunningJobsFinish`, `TestStop_CancelsRunningJobsWhichStayQueued` |
| 7 | Errores problem+json | `TestWriteError_*`, `TestRouter_UnknownRouteIsNotFoundProblem`, `TestRouter_WrongMethodIsMethodNotAllowedProblem`, `TestRequestErrorHandler` |
| 8 | 1201 peticiones → 429; `/healthz` nunca | `TestIPLimit_DefaultLimit`, `TestConcurrent_IPLimitIsExact`, `TestRateLimit_RejectsWith429`, `TestRouter_RateLimitOnlyOnTheAPI`; a mano con `make app-up` (200 200 200 429 con `Retry-After`) |
| 9 | Valkey parado → se atiende | `TestIPLimit_ValkeyDownFailsOpenFast`, `TestRouter_RateLimitFailsOpen`, `TestRateLimit_FailsOpenAndWarnsAtMostOncePerMinute` |
| 10 | Traza en Grafana con el mismo `trace_id` en el log | `TestRouter_TracesRequestsAndLogsTraceID`, `TestOpen_TracesQueriesWithoutParameters`; a mano contra `otel-lgtm` (span `GET /api/v1/me` con hijos `SELECT` de otelpgx, el log con el mismo `trace_id`, métricas con `http_route=/api/v1/me`) |
| 11 | Límites de módulos y features | `golangci-lint` (depguard) y `biome check`, comprobados a mano con imports prohibidos temporales (no quedan en el repo) |
| 12 | Todo en verde | `make check`, `make test-int`, `make test-race` y E2E (Playwright) en local; CI en el PR |

### Desviaciones del plan descubiertas al implementar

- **OTLP por HTTP** (puerto 4318), no gRPC: menos dependencias; `otel-lgtm` acepta los dos.
- **River:** `rivermigrate.MigrateTx` está obsoleto (algunas migraciones de River no pueden compartir transacción). Se usa `Migrate` con un `pg_advisory_lock` de sesión en una conexión dedicada para que dos `omni migrate` a la vez no choquen. `river_migration` se crea después del rol `omni_app` y `Migrate` le quita los permisos.
- **Traza de los jobs:** otelriver guarda el `traceparent` en los metadatos del job, junto a `tenant_id` (otra clave). El span del worker queda **enlazado** (link) a la traza de quien encoló, no como hijo.
- **Jobs únicos:** la unicidad de River ignora los metadatos. Un job único encolado con empresa debe llevar la empresa en sus argumentos (interfaz `jobs.TenantArgs`); si no, `InsertTx` devuelve `ErrUniqueWithoutTenant`. Un job global no puede traer `tenant_id` en sus metadatos (`ErrTenantInMetadata`).
- **Parada del worker:** River arranca con un contexto que no se cancela con la señal; `Stop` primero espera a que los jobs terminen y, al acabarse el tiempo, los cancela (vuelven a estar disponibles).
- **Worker sin workers registrados:** River no acepta un registro vacío; `omni worker` arranca en reposo hasta que la primera spec registre uno.
- **Rate limit:** GCRA (`redis_rate`) permite una ráfaga inicial: en el primer minuto una IP puede llegar a ~2× el límite antes del primer 429; después el ritmo es exacto. Las rutas desconocidas y los 405 bajo `/api/v1` no pasan por el límite (se responden antes); se acepta. Las peticiones sin IP de cliente (socket unix) no se limitan.
- **Trazas:** `client.address`, `network.peer.address` y `url.query` se guardan como `REDACTED`.
- **Biome:** el patrón que funciona es `**/features/*/**` (y en Biome `*` también casa con `..`). depguard v2 en modo `lax` da prioridad al `allow` más largo.
- Aún no hay un cliente de River «solo inserción» en el proceso `api`: llegará con la primera spec que encole desde HTTP.

## 13. Rollout

- **Cambio de configuración que rompe entornos existentes:** hacen falta dos URLs de BD. Pasos en el PR de implementación:
  - Desarrollo: `make dev` ejecuta `omni migrate up` → `make db-app-user` (script idempotente que crea `omni_api` y lo hace miembro de `omni_app`) → `omni all`. Vale también para volúmenes ya existentes. `.env.example` añade `MIGRATION_DATABASE_URL` y `VALKEY_URL`.
  - Compose (`--profile app`): `omni-migrate` usa la URL del dueño y `omni` la de aplicación; añade el servicio `omni-worker`.
  - CI: Testcontainers crea los dos usuarios.
  - Self-hosted/SaaS: documentado en `docs/guides/LOCAL_SETUP.md` y, para producción, en la 0034.
- Sin datos que migrar. Sin feature flags.
- Se actualiza la nota de ADR-0035 (los límites de features con Biome pasan de la 0006 a la 0002).

## 14. Clarificaciones

Decisiones del interrogatorio (Diego aceptó todas las recomendaciones, 2026-12-06):
- P: ¿Una spec o dividirla? → R: **Una**: todo es del módulo `platform` (13 tareas tras la revisión del arquitecto). (Diego, 2026-12-06)
- P: ¿Usuario de aplicación separado o `FORCE ROW LEVEL SECURITY`? → R: **Las dos.** Usuario de aplicación sin permisos de dueño + `FORCE` en cada tabla; las migraciones usan el usuario dueño. Sin empresa no se ve nada. (Diego, 2026-12-06)
- P: ¿Cómo probar la RLS sin tablas con empresa? → R: Tabla creada solo por el test + test de esquema que falla si una tabla con `tenant_id` no tiene RLS activada y forzada. (Diego, 2026-12-06)
- P: ¿Tablas globales y tareas de sistema? → R: `tx.WithoutTenant(ctx, reason, fn)` explícito, con el motivo registrado. (Diego, 2026-12-06)
- P: ¿Qué es "`platform/id` completo"? → R: `id.New()` sin error, `id.Parse()` y generador fijo para tests; sin tipos por entidad todavía. Se añade `platform/clock`. (Diego, 2026-12-06)
- P: ¿Campos de problem+json? → R: `code` estable, `detail`, `instance` (ruta), `request_id`, `trace_id` y `errors` por campo; 5xx sin detalle interno. (Diego, 2026-12-06)
- P: ¿Observabilidad? → R: Trazas y métricas OTel por OTLP a Grafana LGTM, apagadas sin destino; `trace_id` en logs; HTTP, BD y jobs. Sentry fuera (0034). (Diego, 2026-12-06)
- P: ¿River? → R: `omni migrate` aplica sus tablas; jobs en `worker` y `all`; solo la cola `default`; helper que lleva la empresa al job; sin panel web. (Diego, 2026-12-06)
- P: ¿Rate limit? → R: Valkey, 1200/min por IP, `/healthz` y `/readyz` excluidos, 429 con `Retry-After`, deja pasar si Valkey cae; login en la 0003. (Diego, 2026-12-06)
- P: ¿Límites de módulos? → R: depguard con reglas por módulo (las añade `/new-module`) y `noRestrictedImports` de Biome ya en la 0002; se actualiza ADR-0035. (Diego, 2026-12-06)

### Clarificaciones (2026-12-06)
- P: ¿IP real detrás de un proxy? → R: `X-Forwarded-For` solo se lee si la conexión viene de una IP de `TRUSTED_PROXIES`; se toma la primera IP de derecha a izquierda que no sea de confianza. Sin la variable, IP de la conexión. (Diego, 2026-12-06)
- P: ¿Quién crea el rol `omni_app`? → R: Una migración idempotente (`NOLOGIN`, sin contraseña); el operador crea el usuario con login y lo hace miembro. El usuario dueño necesita `CREATEROLE`. (Diego, 2026-12-06)
- P: ¿`VALKEY_URL` obligatoria? → R: Sí con `APP_ENV=production` (el proceso no arranca sin ella); opcional en desarrollo y test. (Diego, 2026-12-06)

## 15. Preguntas abiertas
Ninguna.
