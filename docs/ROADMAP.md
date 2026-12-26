# Product and Engineering Roadmap

The roadmap is capability-based. Phases may overlap for documentation and research, but implementation dependencies must be respected.

## Phase 0 — Discovery and architecture

Deliverables:
- Product vision and scope.
- Chatwoot feature inventory.
- User journeys and domain glossary.
- Bounded contexts and context map.
- Architecture diagrams.
- Initial domain model.
- NFR and threat model.
- Initial ADR set.
- Agent constitution and workflow.

Exit: core architectural decisions reviewed and approved.

## Phase 1 — Platform foundation

- Monorepo and toolchain.
- Go API and React/Vite app.
- PostgreSQL and migrations.
- CI quality gates.
- Structured logging and trace propagation.
- Identity and tenant context.
- Tenant membership and authorization.
- Local Docker Compose.

Exit: two tenants can operate with automated tests proving isolation.

## Phase 2 — Core support workflows

- Users, teams and memberships.
- Contacts and contact identities.
- Inboxes and channel connections.
- Conversations and lifecycle.
- Messages and attachments metadata.
- Manual assignment.
- Basic agent inbox UI.

Exit: an agent can receive, view, assign, reply to and resolve a conversation in a controlled test channel.

## Phase 3 — Reliable messaging infrastructure

- Webhook verification and receipt persistence.
- Message normalization.
- Idempotency.
- Outbox and Inbox patterns.
- Worker runtime and retries.
- Delivery states.
- WebSocket events.
- Conversation ordering and concurrency controls.

Exit: duplicate/reordered webhook and worker retry tests pass without invalid duplicate side effects.

## Phase 4 — Initial channel integrations

Build at least two channels with materially different semantics:
1. WhatsApp Cloud API.
2. Email or Web Chat.

Then add:
- Instagram.
- Facebook Messenger.
- Telegram.
- SMS.
- LINE.
- X/TikTok if API access and policies allow.
- Voice through specialized providers.
- Custom API.

Exit: each provider has documented capabilities, credential lifecycle, inbound/outbound contract tests and operational runbook.

## Phase 5 — Advanced support operations

- Assignment policies and capacity.
- Business hours.
- Snooze and SLA.
- Labels and custom attributes.
- Macros.
- Automation rules and actions.
- Notifications.
- Search and reporting.

Exit: support teams can configure repeatable workflows and assignment policies.

## Phase 6 — SaaS administration

- Plans and entitlements.
- Usage quotas.
- Billing provider integration.
- Tenant administration.
- Audit logs.
- Usage metering.
- Data export and deletion workflows.

Exit: SaaS operator can manage tenants and enforce plan entitlements.

## Phase 7 — AI foundation

- AI provider abstraction.
- AI usage accounting.
- Tenant knowledge bases.
- Document ingestion.
- Chunking and embeddings.
- pgvector retrieval.
- Agent reply suggestions.
- Conversation summaries.
- Evaluation datasets and feedback.

Exit: AI suggestions are grounded in tenant-authorized sources and measurable with evaluations.

## Phase 8 — Controlled automation with AI

- Agent-approved response generation.
- Explicit tenant opt-in.
- Channel policy enforcement.
- Confidence/abstention policy.
- Human escalation.
- Limited autonomous responses for approved use cases.
- Audit and rollback controls.

Exit: automated responses meet defined quality, safety, tenant-isolation and operational thresholds.

## Phase 9 — Scale and hardening

- Load and soak tests.
- Database tuning.
- Worker autoscaling.
- Realtime scaling.
- Backup/restore drills.
- Disaster recovery.
- Security assessment.
- SLOs and alerting.
- Capacity planning.

Exit: measured workload meets approved service objectives.

## Prioritization rule

Do not start advanced automation, campaigns or autonomous AI before the message lifecycle, tenant isolation, delivery reliability and audit trail are dependable.

## After the current work

Ideas gathered on 2026-12-26, checked against what omni has and ordered: [docs/plan/07_IDEAS_DESPUES_DEL_MVP.md](plan/07_IDEAS_DESPUES_DEL_MVP.md).
