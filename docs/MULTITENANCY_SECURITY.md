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

How it works since spec 0004 (ADR-0037):
- The active company lives in the server session (`sessions.active_tenant_id`), never in the URL or the payload. It changes only through `POST /api/v1/me/active-tenant`, creating a company or accepting an invitation, always after checking the membership.
- The tenancy middleware runs after authentication and CSRF: on every request it reads the membership of (active company, user) in a `tx.WithTenant` transaction and puts the company and the role in the context; a membership that no longer exists clears the session's company and the request continues without one (`403 no_active_tenant` on `/tenant/*`; without a session those operations answer `401`). A role change applies on the next request.
- The browser sends `X-Omni-Tenant` with the company the tab believes is active. It is only compared, never used to choose: when another tab switched the session's company, `tenancy.Authorize` answers `409 active_tenant_changed` and nothing changes, so a stale tab never acts on a company it is not showing. Without the header there is no check.
- Handlers of every module call `tenancy.Authorize(ctx, permission)`; roles are fixed (`admin`, `supervisor`, `agent`) and their permissions are a list in the code.
- "My companies" (the switcher) reads `memberships` in a `tx.ForUser` transaction: `app.user_id` comes from the authenticated principal and a read-only policy shows only that person's rows. `ForUser` never writes and is never nested in another scope.
- A company id that comes from outside (choosing the active company, an invitation token) is only a filter or a hint: a foreign or missing company gives the same `404 not_found` or `400 invalid_token`.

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

Implemented for local login in spec 0003 (`specs/0003-identity-local-auth/`):
- Argon2id (m=19 MiB, t=2, p=1) behind a per-process semaphore (`AUTH_HASH_CONCURRENCY`, 503 when it waits more than 5 s); old parameters are rehashed on login; a dummy hash keeps unknown emails as slow as wrong passwords.
- Server sessions: 32 random bytes in an HttpOnly `__Host-` cookie, only the SHA-256 in the database, 7 days idle / 30 days absolute, revoked on logout, password reset (all) and password change (all but the current one); users list and close their own sessions.
- CSRF: `Origin`/`Sec-Fetch-Site` check on every write plus an HMAC token per session in `X-CSRF-Token` (double submit); `SameSite=Lax`.
- Rate limits per email, IP (/64 for IPv6) and user in Valkey with HMAC keys; fail open with a metric.
- No account enumeration: sign-up, resend and "forgot password" answer the same for existing and unknown emails.
- Security events go to logs with an HMAC of the email, never the email or the password. Changes to company settings also go to the audit log (spec 0050): append-only, written in the transaction of the change, readable only by admins.

## 6. Provider credentials

- Encrypt provider tokens/secrets at rest: AES-256-GCM with `SECRETS_ENCRYPTION_KEYS` (ADR-0040, package `internal/platform/credcrypt`). Each blob is bound to its company, row and purpose (AAD) and carries the id of the key that sealed it, so keys rotate without downtime. Production refuses to start without a key or with the public development key.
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
- **Exception: the company id inside the webhook token (spec 0008).** The URL `/webhooks/{provider}/{token}` has no session, so the token itself says which company to open: `base64url(tenant id 16 B ‖ 32 random B)`. This is not trusting a payload: the id only picks which company's transaction runs the lookup, and the lookup then finds a row only if the SHA-256 of the whole token matches it under that company's RLS. A forged token (another company's id in front of someone else's secret) matches nothing and gets `ErrNotFound`, the same as an unknown, malformed, disconnected or archived one. Malformed tokens are rejected before any database work. The token is a bearer secret: the access log, traces (`url.path`, `http.target`) and metrics use the route template `/webhooks/{provider}/{token}`, never the real path (tested in `httpx` and `observability`), and the database keeps only its hash plus an encrypted copy (AAD purpose `webhook_token`) to show it again to admins.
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

The suite of spec 0005 lives in `tests/isolation`. It attacks, from an admin of one company, every operation on the active company, every table with `tenant_id`, every job of a company and the Valkey keys, and runs two companies in parallel. Operations come from the OpenAPI contract, jobs from the real workers and tables from the PostgreSQL catalog: none is listed by hand.

### Adding something new
- **Operation or job:** declare it in the registry file of its module (`tests/isolation/<module>.go`; a new module adds its file to `Modules()` in `registry.go`). An operation is `Tenant`, `User` or `Public`; a `User` or `Public` one says whether it receives a company and, if so, brings its own `Attack`; if it has other ids, `NotACompany` says why. An operation on the active company uses the `TenantForbidden` response for its 403 in the contract (or lives under `/api/v1/tenant`): that is how a wrong classification is caught. A job is `TenantJob` (with `Args`) or `SystemJob`. `make check` fails and names what is missing, without Docker.
- **Example data:** `Body` is a valid request (`Upload` instead, for a multipart file upload); `PathIDs` and `BodyIDs` say which object goes in each id.
- **Table with `tenant_id`:** seed rows in the module's `Seed`, or `make test-int` fails and names the table. Foreign keys between tenant tables include `tenant_id`.
- **Table without `tenant_id`:** add it with its reason to `globalTables` in `internal/platform/tx/schema_integration_test.go`.
- **Valkey:** keys are rate limit counters or start with `t:<tenant_id>:`.

### Adversarial cases
Each spec that makes one of the pending cases possible adds it and updates this table.

| Case | State | Added by |
|---|---|---|
| Tenant A cannot read, change, disconnect, reconnect, archive or list the members of a Tenant B inbox by guessed UUID (404, identical to a missing id) | **Covered** | 0008 `inboxes` |
| Tenant A cannot add a Tenant B person as inbox member (422 `invalid_member`, identical to a nonexistent person) | **Covered** | 0008 `inboxes` |
| An inbox, or an inbox member, cannot point across companies (composite foreign keys, checked at the database as owner) | **Covered** | 0008 `inboxes` |
| A webhook token that names A but belongs to a row of B resolves nothing (`ErrNotFound`), even when the row's hash is set to match the forgery | **Covered** | 0008 `integrations` |
| `external_id_in_use` is identical whichever account another company holds and names no company, account or id | **Covered** | 0008 `inboxes` |
| Sealed tokens and credentials copied from a row of A into a row of B do not open (AAD), and the detail shows no URL or foreign token | **Covered** | 0008 `integrations` |
| The active-account unique index sees other companies' rows under RLS (`ON CONFLICT DO NOTHING` detects them) | **Covered** | 0008 `integrations` |
| Tenant A cannot fetch a Tenant B contact by guessed UUID | The general rule for ids will require it | 0007 `contacts` |
| Tenant A cannot send a message to a Tenant B conversation | Same | 0012 `messaging` |
| Tenant A cannot upload to a Tenant B conversation, download a Tenant B file or send a Tenant B upload by guessed UUID (404, or 409 `attachment_not_available` for the send, identical to a missing id); a widget visitor opens only its own uploads and the files of its own conversation, never a note's; objects in the shared bucket are keyed `t/<tenant_id>/a/<id>` | **Covered** | 0029 `attachments` |
| A worker cannot process a job with mismatched tenant and data | **Covered** | — |
| Cross-tenant foreign key insertion fails | **Covered** (schema rule) | — |
| Cache keys cannot collide across tenants | **Covered** | — |
| Vector retrieval never returns another tenant's knowledge | No AI (out of the MVP) | The AI spec (phase 5+) |
| Search is tenant-scoped | No search yet | 0031 `search` |
| Exports and analytics are tenant-scoped | None yet | 0032 `basic-reports` |
| Websocket subscriptions are tenant-scoped | No realtime yet | 0013 `realtime-gateway` |

## 10. SaaS evolution

Start shared schema. Consider dedicated schemas/databases only for explicit enterprise, residency, performance or contractual requirements. Define a migration/tenant placement strategy before offering dedicated tenancy.
