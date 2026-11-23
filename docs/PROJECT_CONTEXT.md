# Project Context for AI Agents

## 1. Product vision

Build a multi-tenant SaaS omnichannel customer-support platform inspired by Chatwoot. Organizations connect communication channels and manage contacts, conversations, messages, agents, teams, assignments, automations, reporting and AI-assisted support from a unified workspace.

The product should preserve the useful breadth of Chatwoot while improving maintainability, extensibility, operational reliability, observability, tenant isolation and the ability to add AI features.

This is a greenfield rebuild. The existing project is not in production and does not need data migration. Do not perform a line-by-line language translation. Reconstruct behavior from product requirements, official documentation, permitted source-code analysis and observed workflows.

## 2. Product goals

- Unified inbox across communication channels.
- Reliable inbound and outbound message processing.
- Contact identity resolution across channels.
- Conversation lifecycle and assignment.
- Agent, team, role and availability management.
- Configurable automation rules.
- Multi-tenant SaaS with strict tenant isolation.
- Public API, webhooks and extensible provider integrations.
- Real-time agent experience.
- Reporting, auditability and operational visibility.
- Future AI assistance, knowledge bases, RAG and automatic responses.

## 3. Product scope

The target is a broad Chatwoot-inspired platform, not a tiny chat demo. Functional parity should be approached incrementally.

Channel families to investigate and plan:
- WhatsApp Business Platform / Cloud API.
- Instagram Messaging.
- Facebook Messenger.
- Website Live Chat.
- Email.
- Telegram.
- SMS through providers.
- LINE.
- X and other social channels where API access and commercial terms permit.
- Voice/calling through specialized providers.
- Custom API and webhook integrations.

Do not assume that all channels support the same message types, delivery receipts, reactions, templates, editing, deletion, read receipts, threading or media operations. Maintain a capability matrix per provider and version.

## 4. Target users

- SaaS platform administrators.
- Tenant owners and tenant administrators.
- Support supervisors.
- Support agents.
- Read-only/audit users.
- External customers and website visitors.
- Developers integrating through APIs and webhooks.

## 5. Product concepts

- Platform: the SaaS service.
- Tenant / Account: a customer organization boundary.
- User: a person with platform identity.
- Membership: a user's participation in a tenant and its role.
- Team: a group of agents.
- Contact: the customer/person communicating with the tenant.
- Contact Identity: a channel-specific external identity for a contact.
- Channel: a communication type/provider family.
- Channel Connection: an authenticated connection to an external provider/account.
- Inbox: a tenant-managed entry point connected to a channel.
- Conversation: a unit of customer support.
- Message: an inbound/outbound/internal message.
- Assignment: ownership of a conversation by an agent/team.
- Automation: event-triggered condition/action rules.
- AI Knowledge Base: tenant-owned knowledge sources and indexed chunks.

## 6. Non-goals for the initial foundation

- Microservices from day one.
- Kubernetes from day one.
- Kafka without measured need.
- Full CQRS/event sourcing.
- Arbitrary user-supplied code execution in automation rules.
- Treating vector search as the source of truth for business data.
- Duplicating all business rules in frontend code.
- Supporting every provider before the core message lifecycle is reliable.

## 7. Product quality attributes

Security, tenant isolation, correctness under concurrency, reliable message delivery, observability, maintainability, extensibility, accessibility, performance and privacy are first-class requirements.

Every feature specification should state:
- Actor and tenant context.
- Preconditions and permissions.
- Main flow.
- Alternate and failure flows.
- Concurrency/idempotency behavior.
- Audit requirements.
- Events emitted.
- API contract changes.
- Data model changes.
- Unit/integration/E2E tests.
- Acceptance criteria.

## 8. AI agent operating instructions

Before acting:
1. Read `README.md`, this document and relevant architecture/ADR documents.
2. Inspect the existing repository state. Never assume files or dependencies exist.
3. Identify the bounded context and owner module.
4. Check current contracts, migrations and tests.
5. State assumptions and unresolved questions.

While acting:
- Follow the dependency rule: Domain -> no outer layer; Application -> Domain and ports; Infrastructure -> implements ports; Presentation -> Application.
- Keep business rules out of HTTP handlers and React components.
- Do not access another module's private tables or internal implementation directly.
- Use explicit interfaces at real module boundaries; do not create interfaces for every struct by habit.
- Preserve tenant context through HTTP, jobs, events, repositories and storage.
- Use transactions, unique constraints and idempotency for message processing.
- Propagate request and trace context.
- Do not log message bodies, credentials, tokens or unnecessary personal data.
- Do not add a new infrastructure product without an ADR or explicit approval.
- Do not invent provider capabilities. Verify them from official provider documentation.
- Do not mark a task complete without running relevant tests and reporting results.

After acting:
- Update specifications and docs if behavior or contracts changed.
- Include changed files, tests run, results, limitations and follow-up risks.
- Identify any ADR that should be created or amended.

## 9. Source-of-truth hierarchy

1. Accepted ADRs.
2. Approved feature specifications and contracts.
3. Architecture and domain documentation.
4. This project context.
5. Existing implementation.
6. Agent assumptions.

If implementation conflicts with approved architecture, do not silently normalize the documentation to match the implementation. Report the conflict and propose a resolution.

## 10. Reference product

Chatwoot is the primary product reference:
- https://github.com/chatwoot/chatwoot
- https://www.chatwoot.com/hc/user-guide/

Study workflows and capabilities, not merely class names or table layouts. Review the applicable license and attribution obligations before reusing any code, assets, copy or other protected material. Prefer clean implementation based on documented requirements and observed behavior.
