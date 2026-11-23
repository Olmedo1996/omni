# Improvements, Risks and Design Considerations

## 1. Product improvements over a basic Chatwoot-like clone

Potential differentiators:
- Explicit provider capability model.
- Better audit trail and operational diagnostics.
- Strong tenant isolation tests.
- Reliable webhook ingestion and replay.
- Clear message delivery timeline.
- Configurable assignment policies and capacity.
- Unified contact identity management with safe merge workflows.
- Extensible automation engine with bounded actions.
- AI suggestions grounded in tenant knowledge.
- Usage metering and transparent AI cost controls.
- Better integration health dashboard.
- Provider connection diagnostics and token expiry alerts.
- Search across messages, contacts and knowledge sources.
- Human-in-the-loop controls for AI.

These are product opportunities, not automatic MVP requirements.

## 2. High-risk technical areas

### Message delivery semantics
External providers may retry, reorder or time out. A timeout does not prove that a message was not sent. Model uncertain delivery outcomes and reconcile when possible.

### Contact identity
Phone/email/social identity collisions can merge different people or split one person into duplicates. Make linking explicit, explainable and reversible.

### Assignment races
Multiple workers may select the same agent or exceed capacity. Enforce decisions transactionally.

### Tenant isolation
Every query, cache key, attachment, websocket subscription, webhook mapping, vector search and export must be tenant-aware.

### Provider API changes
APIs, scopes, review requirements, rate limits and policies change. Pin API versions where possible and monitor official changelogs.

### Realtime scale
WebSockets create long-lived connections. Plan authentication, authorization, fanout, reconnect, backpressure and horizontal scaling.

### AI privacy
Messages and documents can contain sensitive information. Define provider data handling, retention, tenant opt-in and deletion before enabling AI.

## 3. Improvements to the initial architecture

- Use cursor pagination for message history.
- Use a dedicated search abstraction; begin with PostgreSQL full-text search before adding a separate search cluster.
- Keep attachments in object storage.
- Separate canonical data from analytics read models.
- Use feature flags for incomplete provider capabilities.
- Add integration health state and credential expiry monitoring.
- Add dead-letter/replay tools for failed inbound events.
- Maintain event schema versions.
- Use database constraints as well as application validation.
- Build an admin support view for diagnosing tenant integrations without exposing secrets.
- Use per-provider rate limits and circuit-breaker/backoff behavior.
- Make tenant export/deletion part of the domain design.

## 4. Avoid premature complexity

Do not introduce initially without evidence:
- Kubernetes.
- Kafka.
- Multiple databases per tenant.
- Full event sourcing.
- Full CQRS.
- Separate microservice per bounded context.
- Multiple competing job queues.
- GraphQL alongside REST without a clear need.
- A separate vector database before evaluating pgvector.
- A large generic plugin framework before provider contracts stabilize.

## 5. AI-specific improvements

- AI should suggest before it autonomously sends.
- Every AI response should have traceable model/prompt version and source references.
- Retrieval must enforce tenant and resource permissions.
- Add evaluation before production rollout.
- Track model cost per tenant and feature.
- Add fallback behavior when LLM provider is unavailable.
- Do not let an LLM decide authorization.
- Do not execute arbitrary tools or code from model output.
- Keep AI workflows asynchronous where latency allows.

## 6. Legal and licensing considerations

Chatwoot is a reference product. Before reusing source code, assets, logos, copy or other materials, review the applicable license and obligations. Product inspiration and independently implemented behavior are different from copying protected implementation or branding. Maintain provenance for any reused material and obtain legal review if distributing a derivative work.
