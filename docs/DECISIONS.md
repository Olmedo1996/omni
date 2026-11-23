# Initial Architecture Decision Records

> Las ADR completas viven en `docs/adr/` (índice en `docs/adr/README.md`). Este archivo se conserva como resumen histórico.

This file is an index and summary. Each decision should eventually be split into its own ADR file with Context, Decision, Alternatives, Consequences and Status.

Status vocabulary:
- Proposed
- Accepted
- Deprecated
- Superseded

## ADR-001 — Go for backend
**Status:** Proposed (ver archivo en docs/adr/)  
Use Go for the backend due to concurrency support, deployment simplicity, ecosystem and maintainability.

## ADR-002 — React + Vite for the primary web app
**Status:** Proposed (ver archivo en docs/adr/)  
Use a React + Vite SPA for the authenticated support/admin dashboard. SEO-heavy public marketing pages can be a separate application if needed.

## ADR-003 — Modular Monolith
**Status:** Proposed (ver archivo en docs/adr/)  
Deploy one backend codebase with explicit module boundaries. Extract services only with measured justification.

## ADR-004 — Hexagonal Architecture and pragmatic DDD
**Status:** Proposed (ver archivo en docs/adr/)  
Keep domain rules independent of frameworks and external providers. Apply ports/adapters at meaningful boundaries.

## ADR-005 — PostgreSQL as system of record
**Status:** Proposed (ver archivo en docs/adr/)  
Use PostgreSQL for canonical transactional data. Use pgx and sqlc for explicit typed SQL.

## ADR-006 — Shared-schema multi-tenancy
**Status:** Proposed (ver archivo en docs/adr/)  
Start with tenant-scoped rows, composite constraints and RLS defense in depth. Revisit dedicated tenancy for enterprise requirements.

## ADR-007 — Channel Provider Architecture
**Status:** Proposed (ver archivo en docs/adr/)  
Normalize provider events through adapters while preserving provider-specific capabilities.

## ADR-008 — Transactional Outbox and Inbox
**Status:** Proposed (ver archivo en docs/adr/)  
Use outbox records for reliable publication and consumer deduplication for at-least-once delivery.

## ADR-009 — REST + OpenAPI
**Status:** Proposed (ver archivo en docs/adr/)  
Backend owns OpenAPI contracts. Generate typed frontend clients with Orval.

## ADR-010 — WebSocket realtime
**Status:** Proposed (ver archivo en docs/adr/)  
Use WebSockets for agent UI updates. Realtime gateway does not own domain state.

## ADR-011 — OpenTelemetry and Sentry
**Status:** Proposed (ver archivo en docs/adr/)  
Use OpenTelemetry for distributed traces/metrics and Sentry for error tracking. Propagate W3C trace context and a separate request ID.

## ADR-012 — pgvector for AI retrieval
**Status:** Proposed (ver archivo en docs/adr/)  
Use pgvector within the AI module for tenant-scoped embeddings and retrieval. Do not make vector search a core messaging dependency.

## ADR-013 — No full CQRS/event sourcing initially
**Status:** Proposed (ver archivo en docs/adr/)  
Separate commands and queries where useful, but retain ordinary transactional persistence. Add read models only when justified.

## ADR-014 — No microservices initially
**Status:** Proposed (ver archivo en docs/adr/)  
Keep operational simplicity while enforcing module boundaries and independently scalable worker/API roles.

## ADR-015 — AI human-in-the-loop rollout
**Status:** Proposed (ver archivo en docs/adr/)  
Start with suggestions and agent approval. Autonomous sending requires explicit tenant opt-in, evaluation and safeguards.
