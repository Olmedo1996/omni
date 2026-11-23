# Domain Model and Bounded Contexts

## 1. Module map

### Core customer support
- identity
- tenancy
- contacts
- teams
- inboxes
- conversations
- messaging
- assignments

### Integrations and automation
- channels
- integrations
- automation
- notifications
- webhooks

### SaaS and platform capabilities
- billing
- audit
- analytics
- ai

The list is a capability map, not a requirement to create one microservice per module.

## 2. Module responsibilities

| Module | Owns | Must not own |
|---|---|---|
| identity | Users, credentials/identity links, sessions, authentication | Tenant business data |
| tenancy | Tenants, memberships, tenant settings, roles/plans association | Message lifecycle |
| contacts | Contacts, external identities, contact attributes | Conversation status |
| teams | Teams, team membership, agent availability | Assignment policy execution |
| inboxes | Inbox configuration, channel connection association, inbox membership | Provider protocol implementation |
| channels | Provider adapters, normalization, capabilities | Conversation business rules |
| integrations | OAuth, provider credentials, connection lifecycle | Message domain |
| conversations | Conversation lifecycle, status, priority, participants | Provider HTTP details |
| messaging | Messages, content, attachments metadata, delivery state | Assignment decisions |
| assignments | Assignment policy, ownership, capacity and routing | Provider-specific payloads |
| automation | Rules, conditions, action orchestration | Arbitrary code execution |
| notifications | Notification preferences and delivery | Conversation source of truth |
| billing | Plans, subscriptions, usage and entitlements | Authorization implementation |
| audit | Security/business audit records | General application logging |
| analytics | Reporting/read models | Transactional source of truth |
| ai | Knowledge sources, chunks, embeddings, AI runs and evaluations | Owning canonical conversation data |

## 3. Key relationships

- A Tenant has many Memberships.
- A User can belong to multiple Tenants through Membership.
- A Tenant has many Contacts, Teams, Inboxes and Conversations.
- A Contact can have multiple ContactIdentities.
- An Inbox belongs to a Tenant and is associated with a ChannelConnection.
- A ChannelConnection represents an authenticated provider account/number/page/mailbox.
- A Conversation belongs to a Tenant, Inbox and Contact.
- A Conversation has many Messages.
- A Conversation may have current Agent and Team assignment.
- A Message may have zero or more Attachments.
- A Message may have provider-specific metadata and delivery events.
- Automation rules belong to a Tenant and may be scoped to inboxes/teams.

## 4. Contact identity

Do not assume a person is uniquely identified by a phone number, email or social profile globally.

Model:
- Contact: tenant-owned customer profile.
- ContactIdentity: external identity scoped by provider/channel and relevant provider account.
- Identity linking: explicit and auditable; do not automatically merge contacts based only on matching display names.
- Duplicate resolution: define confidence, manual review and merge history.

## 5. Channel / Connection / Inbox

Keep these concepts separate:
- Channel: type/capability family, e.g. WhatsApp.
- ChannelConnection: a concrete external account or provider credential connection.
- Inbox: tenant-facing operational entry point used by agents.

This permits multiple WhatsApp numbers, pages, mailboxes or widgets in one tenant.

## 6. Conversation lifecycle

Initial statuses to evaluate:
- open
- pending
- snoozed
- resolved

Define legal transitions in domain methods/use cases. Reopening a resolved conversation is an explicit transition. Do not allow arbitrary status field updates.

Conversation invariants to specify:
- Tenant, inbox and contact must belong to the same tenant.
- Assignment must reference an eligible agent/team in the tenant.
- Message sequence/order must be deterministic within the conversation.
- Status changes must be auditable.
- Concurrent updates must not silently overwrite each other.

## 7. Message model

Common message fields may include:
- internal ID
- tenant ID
- conversation ID
- sender/actor
- direction (incoming/outgoing/internal)
- content type
- text or structured content
- attachment references
- external provider message ID
- provider/channel reference
- provider timestamp
- received/persisted timestamp
- delivery state
- safe metadata

Keep provider-specific features as typed extensions or validated provider payload records. Do not place the entire provider payload into an unvalidated JSON blob and make it the domain model.

Delivery state is separate from conversation status. Delivery states may include pending, accepted, sent, delivered, read, failed, with provider-specific mapping.

## 8. Assignment model

Assignment policy strategies:
- manual
- round robin
- least loaded
- capacity based
- team based
- skill based (later)

Availability and capacity are tenant/team policy decisions. Concurrent assignment must be protected by transactional checks, locking or atomic conditional updates.

## 9. Automation model

Rule:
- trigger/event
- scoped tenant/inbox
- ordered conditions
- actions
- enabled state
- version
- execution limits

Actions must be allowlisted and typed. Prevent loops, recursion, unbounded execution and repeated sends. Every execution should be idempotent where possible and auditable.

## 10. Domain event examples

- ContactCreated
- ContactIdentityLinked
- InboxConnected
- ConversationCreated
- ConversationReopened
- ConversationAssigned
- ConversationResolved
- MessageReceived
- MessageCreated
- MessageDeliveryUpdated
- AgentAvailabilityChanged
- AutomationTriggered

Events should describe facts that occurred, not imperative requests. Include event ID, schema version, occurred-at timestamp, tenant context and aggregate reference. Avoid secrets and unnecessary personal data.

## 11. Open domain questions

Resolve through specifications, not assumptions:
- Can a contact be shared between inboxes in one tenant?
- How should identity merge/unmerge work?
- What is the exact definition of an open conversation for capacity?
- Can multiple agents collaborate on one conversation?
- What are assignment ownership and reassignment rules?
- How are email threads mapped to conversations?
- How are WhatsApp 24-hour service windows and templates represented?
- What is the retention/deletion behavior for messages and attachments?
