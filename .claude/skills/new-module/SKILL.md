---
name: new-module
description: Crea el esqueleto de un módulo Go hexagonal en internal/modules/<nombre> con API pública, dominio, app, adapters, test inicial y registro. Usar al empezar un bounded context nuevo.
argument-hint: <nombre-del-módulo>
disable-model-invocation: true
---
Módulo: $ARGUMENTS

1. Comprueba que el módulo está en el mapa de `docs/DOMAIN_MODEL.md`. Si no, pregunta antes de crear.
2. Mira un módulo existente como referencia de estilo (si hay alguno) y `internal/CLAUDE.md`.
3. Crea solo lo necesario:
   - `internal/modules/$ARGUMENTS/$ARGUMENTS.go` (interfaz Service, DTOs, New)
   - `domain/` con un tipo principal y su test table-driven
   - `app/ports.go` y un caso de uso inicial con test usando fakes
   - `adapters/postgres/` vacío solo si ya hay tablas; `db/queries/$ARGUMENTS/`
   - `module.go` y registro en `internal/bootstrap`
4. Añade en `.golangci.yml` (`linters.settings.depguard.rules`) los dos bloques del módulo, copiando los de `identity` y cambiando solo el nombre (`<mod>`):
   ```yaml
        # ---- módulo <mod> ----
        <mod>-internals:
          list-mode: lax
          files: ["**/internal/modules/**", "!**/internal/modules/<mod>/**"]
          deny:
            - pkg: github.com/Olmedo1996/omni/internal/modules/<mod>/domain
              desc: importa solo el paquete raíz del módulo (<mod>)
            - pkg: github.com/Olmedo1996/omni/internal/modules/<mod>/app
              desc: importa solo el paquete raíz del módulo (<mod>)
            - pkg: github.com/Olmedo1996/omni/internal/modules/<mod>/adapters
              desc: importa solo el paquete raíz del módulo (<mod>)
        <mod>-app-no-adapters:
          list-mode: lax
          files: ["**/internal/modules/<mod>/app/**"]
          deny:
            - pkg: github.com/Olmedo1996/omni/internal/modules/<mod>/adapters
              desc: los casos de uso dependen de puertos (app/ports.go), no de adaptadores
   ```
   Las reglas generales (`platform-no-modules`, `domain-pure`) ya cubren a todos los módulos. Comprueba a mano que un import prohibido hace fallar `golangci-lint run --enable-only depguard ./...` y bórralo.
5. Crea el registro de aislamiento `tests/isolation/$ARGUMENTS.go` (spec 0005) y añádelo a `Modules()` en `tests/isolation/registry.go`. Declara ahí sus operaciones y jobs, y siembra en `Seed` filas de cada tabla suya con `tenant_id` (ver `docs/MULTITENANCY_SECURITY.md` §9).
6. Ejecuta `make check`. Informa de la estructura creada.
