# Contrato OpenAPI (fuente de verdad)

`openapi.yaml` + `paths/<modulo>.yaml` + `schemas/` + `responses/` (respuestas comunes, p. ej. `TooManyRequests`). Contract-first (ADR-0017):
- Go: `oapi-codegen` (strict server) genera las interfaces de los handlers, un paquete por tag
  (`internal/platform/httpx/health` para `platform`, `internal/modules/identity/adapters/http` para `identity`).
- Web: Orval genera `web/packages/api-client` (cliente, hooks de TanStack Query, mocks MSW).

`dist/openapi.yaml` es un archivo **generado** (`redocly bundle`, script `bundle:openapi` de `web/`): une los
`$ref` externos en un solo documento, porque oapi-codegen no resuelve referencias a otros archivos. No lo
edites a mano: los dos generadores leen ese bundle y el CI comprueba que está al día.

Cambiar el contrato → `make gen` → commit de lo generado en el mismo PR.
