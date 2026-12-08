# Tareas 0005 · Suite de aislamiento entre empresas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md)

## T1 · Ayudas de test compartidas en `tests/testkit`  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `tests/testkit/*.go`; `internal/modules/tenancy/*_test.go` (usan testkit); `internal/platform/testdb/testdb.go` y `internal/platform/mail/mailtest/mailpit.go` (sin build tag)
- Criterios de aceptación: las ayudas comunes (entorno HTTP, navegador, personas, empresas, Mailpit, Valkey, decodificar) existen solo en `testkit`; las propias de tenancy se quedan allí; mismos tests que antes, en verde; `testkit.Config` sin literales que gitleaks tome por secretos. Diff mecánico: puede superar las 400 líneas.
- Tests a ejecutar: `make check`, `govulncheck ./...`, `go test -tags=integration ./internal/modules/tenancy/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T3

## T2 · Sin sesión, las operaciones de empresa responden 401  [estado: done]
- Módulo dueño: tenancy
- Depende de: T1 (el test de integración usa testkit)
- Archivos probables: `internal/modules/tenancy/{domain/errors.go,app/member.go,app/member_test.go,adapters/http/handler.go,tenancy.go}`, un test de integración
- Criterios de aceptación: las 10 operaciones de empresa responden 401 sin sesión y 403 `no_active_tenant` con sesión sin empresa; test que falla antes del cambio.
- Tests a ejecutar: `make check`, `go test -tags=integration ./internal/modules/tenancy/...`
- ¿Cambia contrato / migración / ADR?: no (cumple el contrato publicado)
- Paralelizable con: T3, T4

## T3 · Reglas de esquema: tablas globales y FK con `tenant_id`  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `internal/platform/tx/schema_integration_test.go`
- Criterios de aceptación: falla nombrando una tabla sin `tenant_id` no listada, una entrada sobrante y una FK entre tablas de empresa sin `tenant_id`; en verde con el esquema actual.
- Tests a ejecutar: `go test -tags=integration ./internal/platform/tx/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T2

## T4 · Registro y declaración obligatoria (sin Docker)  [estado: done]
- Módulo dueño: platform
- Depende de: T1
- Archivos probables: `tests/isolation/{registry,contract,check,world,platform,identity,tenancy}.go` (`world.go` solo con los tipos), `declarations_test.go`, `internal/platform/jobs/jobs.go` (+test), `internal/modules/tenancy/tenancy.go` (alias de args), `go.mod`
- Criterios de aceptación: las 33 operaciones y los 6 jobs declarados; `make check` falla y nombra una operación o job sin declarar, una declaración sobrante, un `CompanyRef` sin decidir o un `HasCompanyRef` sin ataque; autocomprobación con casos falsos (con `$ref`, `allOf`, arrays y objetos anidados); falla también ante una operación o job de empresa mal clasificados y un cuerpo del contrato sin ejemplo. Los ataques de las referencias a empresa se escriben en T6 (hasta entonces son funciones vacías que fallan si se ejecutan; todas las tareas van en el mismo PR).
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T2, T3

## T5 · Mundo A/B y ataques a las operaciones de empresa  [estado: todo]
- Módulo dueño: platform
- Depende de: T2, T4
- Archivos probables: `tests/isolation/{world.go,tenancy.go,operations_integration_test.go,routes_integration_test.go}`
- Criterios de aceptación: los seis pasos de plan §4 por cada operación de empresa, con control 2xx; id ajeno → 404 `not_found`; sin fugas en operaciones de empresa ni en las `GET` de usuario, y el detector salta ante una respuesta legítima de B; B idéntica (incluidos sus `river_job`); rutas del servidor iguales a las del contrato. Comprobar a mano el sabotaje: quitar el filtro de empresa de una consulta de `invitations` **y** desactivar su RLS hace fallar la suite (quitar solo el filtro la deja en verde, porque RLS sigue filtrando).
- Tests a ejecutar: `go test -tags=integration ./tests/isolation/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T3

## T6 · Ataques a las referencias de empresa en usuario y públicas  [estado: todo]
- Módulo dueño: platform
- Depende de: T5
- Archivos probables: `tests/isolation/{tenancy.go,references_integration_test.go}`
- Criterios de aceptación: los ataques de plan §4 para `setActiveTenant`, `previewInvitation`, `acceptInvitation` y `acceptInvitationNew`, con el token `A ‖ secreto` guardado en la invitación de B y sus controles positivos; B sin cambios.
- Tests a ejecutar: `go test -tags=integration ./tests/isolation/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T7, T9

## T7 · Ataques a cada tabla con `tenant_id`  [estado: todo]
- Módulo dueño: platform
- Depende de: T5
- Archivos probables: `tests/isolation/tables_integration_test.go`
- Criterios de aceptación: plan §5; una tabla sin filas sembradas falla (autocomprobado con una tabla falsa).
- Tests a ejecutar: `go test -tags=integration ./tests/isolation/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T6, T8, T9

## T8 · Claves de Valkey y jobs de empresa  [estado: todo]
- Módulo dueño: platform
- Depende de: T5
- Archivos probables: `tests/isolation/{keys_integration_test.go,jobs_integration_test.go,tenancy.go}`
- Criterios de aceptación: plan §6: cada job se inserta de verdad (`UniqueSkippedAsDuplicate == false`) y se espera su estado final; control positivo; `SCAN` tras cada petición con el conjunto de políticas esperado; autocomprobación de claves.
- Tests a ejecutar: `go test -tags=integration ./tests/isolation/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T7, T9

## T9 · Prueba paralela H1  [estado: todo]
- Módulo dueño: platform
- Depende de: T5
- Archivos probables: `tests/isolation/parallel_integration_test.go`, `tests/testkit/env.go`
- Criterios de aceptación: plan §8, incluidos los 200/201 obligatorios y las transacciones `WithoutTenant` intercaladas.
- Tests a ejecutar: `go test -race -tags=integration ./tests/isolation/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T6, T7, T8

## T10 · Documentación  [estado: todo]
- Módulo dueño: platform
- Depende de: T6–T9
- Archivos probables: `docs/MULTITENANCY_SECURITY.md` (§2: 401; §9: tabla de la spec §5.6 y cómo declarar), `internal/CLAUDE.md`, `docs/plan/04_ESTRUCTURA_REPO_MODULAR.md`, `specs/_template/spec.md`, `.claude/skills/new-module/SKILL.md`, `specs/0005-tenant-isolation-suite/spec.md` (estado y verificación)
- Criterios de aceptación: spec §13; `make check` y `make test-int` en verde.
- Tests a ejecutar: `make check`, `make test-int`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## Orden
T1 → (T2, T4) → T5 → (T6, T7, T8, T9) → T10. T3 en cualquier momento antes de T10.
En serie por compartir archivos: T4, T5, T6 y T8 tocan `tests/isolation/tenancy.go`; T2 y T4 tocan `internal/modules/tenancy/tenancy.go`.
