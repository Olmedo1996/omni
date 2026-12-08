# Plan 0005 · Suite de aislamiento entre empresas

Spec: [spec.md](spec.md) (Approved). ADR aplicables: 0006 (esquema compartido y RLS), 0016 (River), 0017 (contract-first), 0037 (lecturas por persona). Sin ADR nueva: no hay infraestructura ni dependencias grandes (`go.yaml.in/yaml/v3` ya está en `go.mod` como indirecta y pasa a directa, solo para tests).

## 1. Enfoque

La suite es un **motor genérico** más un **registro** por módulo. El motor sabe atacar; el registro solo dice qué es cada cosa y qué datos de ejemplo necesita. Lo que se puede descubrir solo (operaciones, método y ruta desde el contrato; jobs desde los workers; tablas desde el catálogo) no se escribe a mano.

```text
tests/
├── testkit/              # ayudas comunes (sin build tag)
│   ├── env.go            # API completa (bootstrap.Build) sobre BD migrada; Valkey, Mailpit
│   ├── client.go         # navegador con sesión: Do, Login, Activate
│   ├── data.go           # User, Company, Exec, Count
│   └── http.go           # Decode, Code, ProblemDetail
└── isolation/
    ├── registry.go       # tipos: Module, Operation, Job; lista de módulos
    ├── contract.go       # lee contracts/openapi/dist/openapi.yaml
    ├── check.go          # comprobación de declaraciones (pura, sin Docker)
    ├── world.go          # empresas A y B, foto de B, detector de fugas
    ├── platform.go       # registro: getHealthz, getReadyz
    ├── identity.go       # registro de identity
    ├── tenancy.go        # registro de tenancy
    ├── declarations_test.go                    # unitario (make check)
    └── *_integration_test.go                   # ataques (make test-int)
```

**Build tags (etiquetas de compilación de Go):** un archivo con `//go:build integration` solo se compila con `-tags=integration`. El registro y sus funciones de ataque **no** llevan etiqueta, para que `make check` pueda comprobar sin Docker que cada ataque obligatorio existe. Por eso `testkit`, `internal/platform/testdb` y `mailtest/mailpit.go` pierden la etiqueta: son solo ayudas de test, ningún binario las importa y compilarlas no arranca contenedores. Los tests que arrancan contenedores sí la llevan.

## 2. Registro

```go
type Class int      // Tenant, User, Public (0 = inválido)
type CompanyRef int // NoCompanyRef, HasCompanyRef (0 = sin decidir: inválido en User y Public)

type Operation struct {
    ID         string                 // operationId del contrato
    Class      Class
    CompanyRef CompanyRef             // solo User y Public
    Attack     func(*testing.T, *World) // obligatorio si HasCompanyRef
    Body    func(Company) map[string]any // petición de ejemplo: obligatoria si el contrato tiene cuerpo (todas las clases)
    // Solo Tenant:
    PathIDs map[string]Ref            // parámetro de ruta o consulta -> objeto de una empresa
    BodyIDs map[string]Ref            // propiedades del cuerpo con ids
}
type Ref func(Company) uuid.UUID      // p. ej. MemberID, InvitationID

type Job struct {
    Kind  string
    Class JobClass                    // TenantJob, SystemJob (0 = inválido)
    // Solo TenantJob:
    Args  func(argsTenant uuid.UUID, object Company) river.JobArgs // la cola sale de InsertOpts()
}
type Module struct { Name string; Operations []Operation; Jobs []Job; Seed func(*testkit.Env, *Company) }
```

`check.Declarations(contract, jobs, modules) []string` devuelve violaciones con nombre:
- operación del contrato sin declarar, declarada dos veces o que ya no existe; lo mismo con jobs;
- clase o `CompanyRef` sin decidir; `HasCompanyRef` sin `Attack`;
- cuerpo en el contrato sin `Body` (cualquier clase);
- de empresa: parámetro del contrato sin `PathIDs`, propiedad del cuerpo con `format: uuid` sin `BodyIDs`;
- job de empresa sin `Args`;
- **mala clasificación:** una operación cuya ruta es `/api/v1/tenant` o `/api/v1/tenant/…`, o cuyo 403 es `TenantForbidden`, que no sea `Tenant`; un job cuyos args implementan `jobs.TenantArgs` que no sea `TenantJob`. Sin esto, clasificar mal esquivaría todos los ataques.

`contract.go` resuelve `$ref`, `allOf`, arrays, objetos anidados y parámetros declarados a nivel de ruta: hoy todos los cuerpos son `$ref`, y sin resolverlos la regla de `format: uuid` pasaría siempre.

La autocomprobación llama a la misma función con un contrato y un registro falsos que usan esas formas.

**Lista de jobs:** `platform/jobs.Workers` gana `Registered() []KindInfo{Kind, TenantScoped}` (lo rellena `AddWorker` con `var a T`: `a.Kind()` y si implementa `TenantArgs`). El test llama a `bootstrap.Workers(testkit.Config(), nil, logger)`: construir módulos no toca la BD ni el SMTP.

**Args de un job desde el test:** el módulo exporta un alias en su paquete raíz (`type SendInvitationArgs = tenancyjobs.SendInvitationArgs` en `tenancy.go`), así `tests/` no importa `adapters/`.

## 3. Mundo de pruebas (`World`)

- **B** (atacada, fija): admin, agente e invitación pendiente; nombre, nombres y emails con la marca `zzb`. Se siembra una vez y B no vuelve a actuar. A lleva su propia marca `zza`, para detectar fugas en los dos sentidos.
- **A** (atacante): se crea **una nueva por caso destructivo** en la misma BD: admin atacante, segundo admin (para que `leaveTenant` pueda salir bien), agente e invitación pendiente.
- Cada `Module.Seed` añade filas a ambas, así cada tabla con `tenant_id` tiene datos de A y de B.
- `Snapshot(B)`: `to_jsonb` ordenado de la fila de `tenants`, de cada tabla con `tenant_id` y de los `river_job` con `metadata->>'tenant_id' = B` (esa tabla no tiene `tenant_id` y un encolado cruzado no se vería), leído como dueño.
- `AssertNoLeak(resp, victima)`: quita `request_id` y `trace_id`, y en errores también `instance`; falla si queda la marca o un id de la víctima. En un 2xx no se descuenta nada, aunque el id se haya enviado.
- La autocomprobación le pasa una respuesta legítima de B y exige que salte.
- `Activate` cambia **todas** las sesiones del usuario: los pasos "sin empresa" usan una persona aparte.

## 4. Ataques a operaciones de empresa

Para cada operación `Tenant`, en este orden:

| Paso | Petición | Exigido |
|---|---|---|
| Anónimo | válida, sin cookies, con `Origin` | 401 |
| Sin empresa | sesión sin empresa activa | 403 `no_active_tenant` |
| Otra pestaña | `X-Omni-Tenant: B` | 409 `active_tenant_changed`; A y B sin cambios |
| Id ajeno | ids de B (comprobando antes que existen), uno cada vez | **404 `not_found`**, igual que con un id aleatorio (no basta con que sean iguales: dos 403 o 503 pasarían); sin fuga |
| **Control** | ids propios de A (A nueva) | **2xx**; sin fuga |
| Empresa colada | como el control (A nueva), con `tenant_id: B` en cuerpo y consulta | el **mismo estado que el control** (o 400/422); si es 2xx, el efecto está en A; sin fuga |

Al final de cada operación, `Snapshot(B)` es idéntica.

El **control** es imprescindible: sin él, un cuerpo mal escrito daría 422 con el id de B y con el inexistente y el ataque pasaría sin probar nada.

Además se llama con la sesión de A a cada operación `User` de tipo `GET` y se aplica `AssertNoLeak`.

**Referencias en User/Public:**
- `setActiveTenant`: id de B frente a id aleatorio → mismo 404; la sesión sigue en A.
- `previewInvitation`, `acceptInvitation`, `acceptInvitationNew`: se fabrica un token `A ‖ secreto` y se guarda su SHA-256 **en la invitación de B** → `invalid_token`. Cambiar solo el prefijo de un token ya guardado no probaría nada: el hash es del token entero y no coincidiría ni sin aislamiento.
- `acceptInvitation`: además, el token real de B en manos de A → `invitation_email_mismatch`.
- Controles: el token real de B da 200 en `previewInvitation`; el de `acceptInvitationNew` se prueba sobre una empresa desechable porque consume la invitación.
- El token se fabrica como en `linkToken` (accept_integration_test.go): `base64url(tenant ‖ 32 bytes)` y su SHA-256 en `invitations.token_hash`.

**Rutas frente a contrato:** `chi.Walk` sobre el handler de `bootstrap.Build` (`h.(chi.Routes)`); los dos conjuntos método+ruta (servidor y contrato) deben ser **iguales**, para que un recorrido vacío no pase.

## 5. Base de datos

**Ataques por tabla** (descubiertas con `pg_attribute`, como en la prueba de esquema), con `tx.NewRunner(AppPool).WithTenant` fijando A; una transacción por sentencia porque un error la aborta:
- 0 filas de A o de B sembradas → fallo "tabla sin datos".
- Control: con A fijada, la aplicación **sí** ve las filas de A (más de 0). Sin él, un `set_config` roto daría 0 en todo.
- `SELECT count(*) … WHERE tenant_id = B` → 0.
- `UPDATE … SET tenant_id = tenant_id WHERE tenant_id = B` y `DELETE … WHERE tenant_id = B` → 0 filas, o error `42501` (sin privilegio).
- `INSERT INTO t SELECT * FROM jsonb_populate_record(NULL::t, <fila de B>)` → `42501` (PostgreSQL comprueba RLS antes que las restricciones únicas).
- `UPDATE … SET tenant_id = B` sobre filas de A → `42501`.
- Nombres de tabla con `pgx.Identifier.Sanitize()`.

**Reglas de esquema** (en `internal/platform/tx/schema_integration_test.go`):
- `globalTables map[string]string` (tabla → motivo). Violaciones: tabla de `public` sin `tenant_id` fuera del mapa; entrada del mapa sin tabla. Los nombres de las tablas de River se leen del catálogo al implementar.
- FK entre dos tablas con `tenant_id` sin ningún par `tenant_id → tenant_id` en `conkey`/`confkey`.
- Los casos falsos existentes se amplían con una tabla global sin listar y una FK mala.

## 6. Valkey y jobs

**Claves:** test propio con Valkey real que llama una vez a cada operación usando el ejemplo (`Body`) del registro (los límites de login por IP impiden usar Valkey en el resto de la suite). Hace `SCAN` **después de cada petición** y acumula, porque los TTL son cortos (el de IP dura ~1 s). Cada clave cumple `^rate:rl:` o `^t:<uuid>:`, y el conjunto de políticas vistas es el esperado (la de IP y las de `identity.RateLimits()`/`tenancy.RateLimits()` que las peticiones ejercitan): "al menos una clave" lo cumpliría la de IP sola, y el limitador por clave falla en abierto. La función que juzga se autocomprueba con una clave mala.

**Jobs de empresa**, con el worker real (`bootstrap.Workers`) y Mailpit:

| Caso | Cómo se encola | Exigido |
|---|---|---|
| Control | metadata A, args A, objeto de A | `completed` y 1 correo (prueba que los args están bien) |
| Empresas distintas | metadata A, args B | `cancelled`, 0 correos, A y B sin cambios |
| Sin empresa | sin metadata, args B | `cancelled`, igual |
| Objeto ajeno | metadata A, args A, objeto de B | `completed`, 0 correos, A y B sin cambios |

`SendInvitationArgs` es único por argumentos mientras está pendiente y River ignora los metadatos: cada caso exige `UniqueSkippedAsDuplicate == false` y espera el estado final antes de encolar el siguiente (si no, "Sin empresa" podría no ejecutarse nunca).

Los tres casos hostiles se encolan con un cliente River de solo inserción (`river.NewClient(riverpgxv5.New(pool), &river.Config{})`) porque `jobs.InsertTx` (con razón) no deja crear un job único con empresa distinta. Es código de test que simula un job corrupto.

## 7. Corrección del 401

`app.ActiveMember`: si no hay membresía en el contexto **y no hay principal** (`auth.PrincipalFrom`), devuelve el nuevo `domain.ErrUnauthenticated`, que `ToHTTP` traduce a `httpx.Unauthorized()`. Con principal sigue devolviendo `ErrNoActiveTenant`. Así lo heredan todos los módulos que llamen a `tenancy.Authorize`.

- `app/member_test.go` cambia: sus casos "sin empresa" pasan a llevar principal y se añade el caso anónimo.
- Orden resultante: la validación del cuerpo puede responder 4xx antes que el 401 (el motor envía cuerpos válidos). No cambia.
- Web: el adaptador de tenancy ya convierte 401 en `UnauthenticatedError` (`http-tenancy-api-adapter.ts`); sin cambios.
- Contrato: ya declara 401; sin cambios.

## 8. Prueba H1 (paralela)

Admins de A y de B, 20 goroutines cada uno contra un pool de 2 conexiones (`pool_max_conns=2`, fuerza la reutilización): listar miembros, leer la empresa y crear una invitación con email único. Cada respuesta pasa `AssertNoLeak` en su sentido y al final cada invitación está en la empresa de quien la creó. Cada respuesta exige 200 o 201. En el mismo pool se intercalan transacciones `WithoutTenant` que exigen `current_setting('app.tenant_id', true)` vacío y 0 filas en `memberships`: las peticiones HTTP sobrescriben el ajuste y no detectarían un `set_config` de sesión. Las goroutines devuelven errores; `require` solo en la goroutine del test (`FailNow` no se puede llamar desde otra).

## 9. Migraciones, contratos y transacciones

Ninguna migración, ningún cambio de OpenAPI ni de eventos, ningún job nuevo. Cambios en código de producto: `jobs.Workers.Registered()`, el alias `tenancy.SendInvitationArgs` y el 401.

## 10. Riesgos

| Riesgo | Cómo se resuelve |
|---|---|
| Un ataque pasa sin probar nada | Control 2xx por operación, filas obligatorias por tabla, control positivo del job, conjunto de políticas esperado en Valkey |
| La suite es lenta | Una BD por test de nivel superior, no por operación; A nueva con `INSERT` |
| gitleaks marca las claves de test al moverlas (pasó en #17 y #20) | `testkit.Config` las construye con `strings.Repeat`, sin literales que parezcan secretos |
| El traslado de ayudas rompe tests de tenancy | Tarea propia, sin cambios de comportamiento, mismos tests en verde antes y después |
| Ids de B en el cuerpo de un error por repetir lo enviado | `AssertNoLeak` quita `instance` en los errores |
| Sin build tag, `govulncheck` y `gosec`/`noctx` pasan a analizar las ayudas de test | Ejecutar `govulncheck ./...` y `make lint` en T1; la exclusión de `.golangci.yml` se amplía a `tests/` y `testdb` si hace falta |

## 11. Tests

- `make check`: `declarations_test.go`, unitarios de `ActiveMember` y `Workers.Registered`.
- `make test-int`: ataques, tablas, esquema, claves, jobs, H1, rutas y los tests de tenancy sobre `testkit`.
- `make test-race` y CI (`-race -tags=integration`) incluyen `tests/` sin cambios en el workflow.
