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
4. Añade la regla de depguard/go-arch-lint para que otros módulos solo importen el paquete raíz.
5. Ejecuta `make check`. Informa de la estructura creada.
