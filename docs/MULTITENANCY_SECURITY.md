# Multi-tenancy and Security

## 1. Initial tenancy strategy

Start with PostgreSQL shared database and shared schema, with explicit tenant ownership on tenant-scoped records.

This reduces operational complexity while the product and data model evolve. It does not remove the need for rigorous isolation.

## 2. Tenant context

- Resolve tenant from authenticated membership and/or validated tenant selection.
- Never trust a tenant ID supplied by the browser without authorization.
- Carry tenant context through HTTP handlers, application use cases, transactions, workers, events, cache keys and object storage authorization.
- Background events must carry a validated tenant reference.
- System-level jobs must use an explicit privileged context and audited purpose.

## 3. Database protections

- Add `tenant_id` to tenant-owned tables.
- Use composite unique constraints and foreign keys where they prevent cross-tenant references.
- Index common access patterns beginning with tenant ID where appropriate.
- Evaluate PostgreSQL Row Level Security as defense in depth.
- Set tenant context transaction-locally; avoid leaking session settings across pooled connections.
- Test RLS behavior with the same database role used by the application.
- Do not treat RLS as a replacement for application authorization.

## 4. Authorization

Use RBAC with resource-level checks:
- platform roles
- tenant roles
- team/inbox memberships
- conversation access rules where needed
- API token scopes

Authorization must be enforced on the backend for every protected operation. Frontend route guards are not security controls.

## 5. Identity and sessions

Evaluate a mature identity provider or secure application-managed identity based on requirements. Avoid implementing password cryptography, MFA or session security casually.

Requirements:
- secure password hashing if passwords are managed locally
- MFA support roadmap
- secure session lifecycle and revocation
- CSRF protection where cookie auth is used
- secure cookies
- rate limiting and abuse protection
- password reset and account recovery
- audit of sensitive identity changes

## 6. Provider credentials

- Encrypt provider tokens/secrets at rest using managed keys or envelope encryption.
- Never return secrets to frontend after initial setup.
- Restrict decryption to the integration adapter.
- Support rotation, revocation and expiry.
- Redact credentials from logs, traces, errors and audit metadata.
- Use a secret manager in production.

## 7. Webhooks

- Verify signatures and timestamp/replay protections where supported.
- Rate limit endpoints.
- Validate payload size and schema.
- Avoid trusting tenant IDs in payloads.
- Persist accepted events safely.
- Prevent SSRF when downloading provider media or processing user URLs.
- Keep provider-specific webhook verification in adapters.

## 8. Data privacy

- Define retention policies for messages, attachments, AI prompts and embeddings.
- Provide tenant-level deletion/export workflows.
- Minimize personal data in logs.
- Define data residency and backup retention requirements.
- Treat embeddings as potentially sensitive derived data.
- Ensure deletion cascades or tombstones cover derived AI chunks and caches.

## 9. Isolation tests

Create adversarial tests:
- Tenant A cannot fetch Tenant B contact by guessed UUID.
- Tenant A cannot send a message to Tenant B conversation.
- Tenant A cannot download Tenant B attachment.
- A worker cannot process event with mismatched connection and tenant.
- Cross-tenant foreign key insertion fails.
- Cache keys cannot collide across tenants.
- Vector retrieval never returns another tenant's knowledge.
- Search, exports, analytics and websocket subscriptions are tenant-scoped.

## 10. SaaS evolution

Start shared schema. Consider dedicated schemas/databases only for explicit enterprise, residency, performance or contractual requirements. Define a migration/tenant placement strategy before offering dedicated tenancy.
