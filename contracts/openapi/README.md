# Contrato OpenAPI (fuente de verdad)

`openapi.yaml` + `paths/<modulo>.yaml` + `schemas/`. Contract-first (ADR-0017):
- Go: `oapi-codegen` (strict server) genera las interfaces de los handlers.
- Web: Orval genera `web/packages/api-client` (cliente, hooks de TanStack Query, mocks MSW).
Cambiar el contrato → `make gen` → PR propio. Se crea en la tarea 0.12 (walking skeleton).
