# Target Architecture

## 1. Architectural decision

Use a Modular Monolith with Hexagonal Architecture and pragmatic Domain-Driven Design.

The initial system is one deployable backend codebase, with separately runnable process roles where operationally useful:
- HTTP API.
- Background workers.
- Realtime gateway (may initially run within API process if simple).
- Scheduler.

Modules have explicit boundaries and communicate through application interfaces and documented events. They are not separate services initially.

## 2. Why not microservices initially?

A greenfield product needs fast feedback and coherent domain modeling. Early microservices introduce network failure modes, distributed transactions, deployment complexity, service discovery and duplicated operational work before boundaries are understood.

The modular monolith must nevertheless be designed for extraction:
- Explicit module ownership.
- No cross-module private database access.
- Stable contracts.
- Events for asynchronous side effects.
- Stateless API processes where possible.
- Independent worker scaling.
- No hidden in-memory state required for correctness.

Extract a module only when justified by independent scaling, fault isolation, team ownership, deployment cadence or regulatory isolation.

## 3. Logical layers

### Presentation
HTTP handlers, request/response DTOs, authentication middleware, WebSocket protocol and API versioning.

### Application
Use cases, commands, queries, orchestration, transaction boundaries, authorization checks and ports required by use cases.

### Domain
Entities, aggregates, value objects, domain services, invariants and domain events. No framework, database, Redis, HTTP or provider dependencies.

### Infrastructure
PostgreSQL repositories, provider adapters, Redis adapters, object storage, job execution, external API clients and telemetry exporters.

## 4. Dependency direction

- Presentation -> Application.
- Application -> Domain and application-owned ports.
- Infrastructure -> ports and domain/application contracts.
- Domain -> no outer layer.
- Modules must not import another module's infrastructure or private persistence package.

Prefer application-level facades for cross-module use cases. Use events for decoupled reactions and direct application calls for synchronous operations that require an immediate result.

## 5. Suggested repository layout

```text
/
├── apps/
│   ├── api/                 # Go API entrypoint
│   ├── worker/              # Background worker entrypoint
│   └── web/                 # React + Vite application
├── backend/
│   ├── modules/
│   │   ├── identity/
│   │   ├── tenancy/
│   │   ├── contacts/
│   │   ├── teams/
│   │   ├── inboxes/
│   │   ├── conversations/
│   │   ├── messaging/
│   │   ├── assignments/
│   │   ├── channels/
│   │   ├── integrations/
│   │   ├── automation/
│   │   ├── notifications/
│   │   ├── analytics/
│   │   ├── billing/
│   │   ├── audit/
│   │   └── ai/
│   ├── shared/
│   └── bootstrap/
├── frontend/
│   └── src/
│       ├── app/          # router y composición de rutas (ADR-0036)
│       ├── modules/      # domain, application, ports, adapters, presentation
│       └── shared/       # di (contenedor), http
├── contracts/
│   ├── openapi/
│   ├── events/
│   └── schemas/
├── infrastructure/
│   ├── docker/
│   ├── postgres/
│   ├── redis/
│   └── observability/
├── docs/
├── specs/
└── scripts/
```

Do not create duplicate frontend or backend source trees. The exact Go package layout can be refined in an ADR before scaffolding.

## 6. Go module structure

Within a module, use only the packages needed:

```text
conversations/
├── domain/
├── application/
│   ├── commands/
│   ├── queries/
│   └── ports/
├── infrastructure/
│   └── postgres/
└── presentation/
    └── http/
```

Not every module requires all folders. Avoid empty layers and excessive abstractions. Keep package APIs small.

## 7. Module communication

Synchronous:
- Application service calls another module's published application interface when an immediate answer is required.
- Do not import another module's repository implementation.

Asynchronous:
- Domain events express facts within a bounded context.
- Integration events express stable facts for other modules or external consumers.
- Transactional Outbox stores event records in the same transaction as business changes.
- Workers publish/process events with retries and idempotency.
- Consumers use an Inbox/deduplication record where required.

Do not publish an event before its database transaction commits.

## 8. Data ownership

PostgreSQL may be a shared physical database, but each module owns its tables and migrations. Other modules access data through published application contracts or read models explicitly designed for sharing.

Avoid cross-module joins in business logic. Carefully justified reporting queries may use dedicated read models or analytics pipelines.

## 9. Runtime topology

Initial deployment:
- Multiple API replicas behind a reverse proxy/load balancer.
- Worker replicas scaled by queue depth and workload.
- PostgreSQL as system of record.
- Redis for cache, ephemeral coordination and realtime fanout where appropriate.
- S3-compatible object storage for attachments.
- WebSocket connections authenticated and authorized per tenant/resource.

Do not depend on process-local memory for message correctness, assignment uniqueness or event delivery.

## 10. Scalability principles

- Stateless HTTP API.
- Bounded database connection pools.
- Query/index review based on measurements.
- Pagination for all potentially large collections.
- Cursor pagination for message timelines.
- Backpressure and bounded worker concurrency.
- Per-provider rate limiting.
- Retry with exponential backoff and jitter.
- Dead-letter/failed-job handling.
- Separate scaling for API, workers and realtime.
- Object storage for large media, not PostgreSQL blobs.
- Read replicas only after measured read pressure and consistency requirements are understood.

## 11. Frontend architecture

React + Vite SPA:
- TanStack Router for typed, file-based routing.
- TanStack Query for server state and cache.
- Zustand only for cross-component client/UI state.
- TanStack Virtual for long conversation/message lists when profiling justifies it.
- Feature-oriented organization.
- OpenAPI-generated API clients.
- WebSocket events update/invalidate TanStack Query cache.
- Route guards are UX controls; backend authorization remains authoritative.

## 12. Public interfaces

REST API documented with OpenAPI 3. Version public contracts deliberately. Webhooks must be signed, retryable and have documented delivery semantics. Realtime events need a versioned envelope and authorization rules.

## 13. Architecture fitness functions

Automate checks for:
- Forbidden package dependencies.
- No domain imports from infrastructure/framework packages.
- Tenant context required in protected application operations.
- Migrations and schema consistency.
- OpenAPI generation drift.
- Frontend typecheck/lint.
- Unit/integration tests.
- Race detector in Go CI.
