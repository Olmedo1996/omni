# Technology Stack

## 1. Backend

| Concern | Choice | Rationale |
|---|---|---|
| Language | Go | Simplicity, concurrency, deployment and ecosystem |
| HTTP | `net/http` + Chi | Standard library compatibility and lightweight routing/middleware |
| Database driver | pgx | PostgreSQL-native driver and pool |
| SQL generation | sqlc | Typed code generated from explicit SQL |
| Migrations | goose | Versioned SQL migrations |
| Validation | Explicit request validation; evaluate a small validator | Avoid leaking transport validation into domain |
| Logging | `log/slog` | Standard structured logging |
| API contract | OpenAPI 3 | Frontend/client generation and external documentation |
| Testing | `testing`, Testify where useful | Standard Go testing with optional assertions |
| Integration tests | Testcontainers for Go | Real PostgreSQL/Redis in tests |
| Telemetry | OpenTelemetry Go | Traces, metrics and context propagation |
| Error tracking | Sentry Go SDK | Exception reporting and release context |

### HTTP framework choice

Use Chi rather than adopting a large framework by default. Chi is idiomatic with `net/http`, supports composable middleware and does not lock the application into a proprietary runtime. Gin is also widely used and valid; if the team later prefers Gin, compare middleware, testing and ecosystem needs through an ADR. Do not choose a framework based on benchmark claims alone.

### Go engineering conventions

- Use supported stable Go release at repository creation; pin toolchain in CI.
- Run `go test ./...`.
- Run `go test -race ./...` in CI or scheduled quality jobs.
- Use `context.Context` for request/job cancellation and deadlines.
- Never store request-scoped mutable data in package globals.
- Use bounded goroutines and explicit shutdown.
- Wrap errors with operation context; preserve error identity where needed.
- Do not panic for ordinary business or infrastructure failures.
- Keep interfaces small and consumer-owned.
- Use transactions for multi-row invariants.

## 2. Frontend

| Concern | Choice | Usage |
|---|---|---|
| Build/dev server | Vite | Fast SPA development/build |
| UI | React | Component model |
| Language | TypeScript | Static typing |
| Routing | TanStack Router | Typed routes, search params, route loaders |
| Server state | TanStack Query | Fetching, caching, mutations, invalidation |
| Virtualization | TanStack Virtual | Long lists and timelines when required |
| UI components | shadcn/ui | Owned, composable component source |
| Styling | Tailwind CSS | Utility styling |
| Forms | React Hook Form | Form state and validation integration |
| Schemas | Zod | Runtime validation and inferred types |
| Client state | Zustand | Small UI-only shared state |
| API generation | Orval | Generate typed clients and optional TanStack Query hooks |
| Unit/component tests | Vitest + Testing Library | Fast component and logic tests |
| Browser E2E | Playwright | Critical user journeys |
| Mock API | MSW | Frontend tests without live backend |

### State management rules

- TanStack Query owns server state.
- Zustand owns transient UI state only: open panels, local preferences, temporary selections.
- Do not mirror all API entities into Zustand.
- URL/search parameters own shareable navigation state, filters and pagination where appropriate.
- WebSocket events should update or invalidate the relevant Query cache entries.

### TanStack Virtual

Do not virtualize every list automatically. Use it for large message histories, conversation lists or contact tables after measuring rendering performance. Virtualization complicates dynamic row heights, focus, accessibility and scroll anchoring.

### React Hook Form vs TanStack Form

Use React Hook Form + Zod initially because it is mature and widely adopted. TanStack Form is a reasonable alternative, but do not use both in the same application without a clear reason.

### shadcn/ui

Treat components as application-owned source, not a remote UI runtime. Establish design tokens, accessibility rules and component conventions before generating many screens.

## 3. OpenAPI workflow

- Backend owns the OpenAPI contract.
- Keep the canonical specification in `contracts/openapi/`.
- Generate TypeScript clients using Orval.
- Prefer generated fetch clients/hooks; customize a shared transport layer for auth, correlation headers, error normalization and base URL.
- Never manually edit generated files.
- CI should regenerate and fail if generated output is stale.
- Use Zod for runtime validation at boundaries where required; TypeScript types alone do not validate network data.

## 4. Data and infrastructure

| Concern | Choice |
|---|---|
| Primary relational database | PostgreSQL |
| Vector extension | pgvector |
| Cache / ephemeral coordination | Redis |
| Object storage | S3-compatible storage; MinIO locally |
| Background jobs | Evaluate River or a small Outbox-driven worker implementation |
| Realtime | WebSockets |
| Local environment | Docker Compose |
| Reverse proxy | Caddy or Traefik |
| CI | GitHub Actions |

### Queue decision

Do not add multiple queue systems. Start with a transactional outbox and workers. Evaluate River if PostgreSQL-backed job management is suitable. Add NATS JetStream only when independent event streaming/fanout or throughput requirements justify it. Kafka is not an initial requirement.

## 5. Testing stack

Backend:
- Go standard `testing`.
- Testify for assertions/suites only where it improves clarity.
- Testcontainers for PostgreSQL and Redis integration tests.
- `go test -race`.
- Fuzz tests for parsers, webhook payloads and normalization code where valuable.

Frontend:
- Vitest.
- React Testing Library.
- MSW.
- Playwright for E2E.

Contracts:
- OpenAPI linting and compatibility checks.
- Provider adapter contract tests.
- Event schema compatibility tests.

## 6. Version policy

Do not hardcode "latest" in generated instructions. At repository bootstrap:
- Select currently supported stable releases.
- Pin Go, Node and package manager versions.
- Commit lockfiles.
- Use reproducible container images.
- Update dependencies deliberately and test changes.
- Record significant version upgrades in ADRs or release notes.
