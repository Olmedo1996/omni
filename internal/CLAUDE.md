# Backend (Go)

## Anatomía de un módulo (`internal/modules/<mod>/`)
- `<mod>.go` API pública (interfaz `Service`, DTOs, `New`). Lo único que otros módulos importan.
- `domain/` entidades, invariantes, máquina de estados. Sin imports de infraestructura ni de `app/`.
- `app/` casos de uso + `ports.go` (interfaces que necesita). Aquí van autorización y transacciones.
- `adapters/postgres` (sqlc) y `adapters/http` (implementa la interfaz generada por oapi-codegen).
- `module.go` cablea dependencias. Registro en `internal/bootstrap`.
- No crees carpetas vacías ni interfaces sin necesidad real (≥2 implementaciones o límite de módulo).
- Límites comprobados por depguard en `golangci-lint` (`.golangci.yml`): otros módulos solo importan el paquete raíz; `app/` no importa `adapters/`; `domain/` no importa infraestructura ni `platform` (salvo `id` y `clock`); `platform` no importa módulos ni `bootstrap`. `/new-module` añade los bloques de cada módulo.

## Convenciones
- `context.Context` primer parámetro; respeta cancelación; timeouts explícitos para red y SQL.
- Errores: `fmt.Errorf("op: %w", err)`; errores de dominio tipados (`domain.ErrInvalidTransition`), mapeados a HTTP en el adapter.
- Sin `panic` para errores normales. Sin estado mutable global.
- Goroutines siempre acotadas (`errgroup.SetLimit`) y con shutdown limpio.
- IDs UUIDv7 (`platform/id`). Tiempo vía `platform/clock` (inyectable en tests).
- Logs con `slog` y campos estructurados; nunca contenido de mensajes.
- SQL en `db/queries/<mod>/*.sql`; luego `make gen`. Consultas de listas con índice y `EXPLAIN ANALYZE` revisado.

## Tests
- Dominio: unitarios puros, table-driven.
- Casos de uso: con fakes de los puertos.
- Repos: integración con Testcontainers (`//go:build integration`).
- Concurrencia/idempotencia: test con N goroutines contra PostgreSQL real comprobando invariantes (skill `/concurrency-test`).
- Aislamiento de tenant: toda operación, job o tabla nueva se declara en `tests/isolation/<módulo>.go` (spec 0005); si falta, `make check` o `make test-int` fallan. Cómo hacerlo: `docs/MULTITENANCY_SECURITY.md` §9. Los casos "A no ve B" propios de una regla del módulo van además junto a su código.
- Ayudas de tests de API (entorno completo, navegador con sesión, personas y empresas): `tests/testkit`. No las dupliques en un módulo.
