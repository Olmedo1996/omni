# Messaging, Channels and Concurrency

## 1. Core principle

All providers translate external events into a normalized internal event model. Conversation and message business rules remain provider-independent.

Do not force all providers into identical capabilities. Maintain a provider capability matrix and expose optional capabilities explicitly.

## 2. Provider adapter responsibilities

- Verify webhook signatures/tokens.
- Parse provider-specific payloads.
- Normalize sender, recipient, content, attachments and timestamps.
- Preserve provider message/event identifiers.
- Map provider status events.
- Send outbound messages.
- Handle provider rate limits and errors.
- Refresh OAuth tokens where applicable.
- Document unsupported capabilities.

Adapters must not decide assignment, conversation resolution or tenant business policy.

## 3. Capability interfaces

Prefer small capability interfaces rather than one huge interface:
- InboundWebhookVerifier
- InboundEventParser
- OutboundMessageSender
- MediaDownloader
- TemplateCatalog
- OAuthAuthorizer
- DeliveryStatusMapper
- Conversation/thread capability where relevant

A provider implements only capabilities it supports.

## 4. Inbound flow

1. Receive webhook or poll event.
2. Verify authenticity and resolve the configured connection.
3. Resolve tenant and inbox from trusted connection configuration, not untrusted payload tenant IDs.
4. Persist the raw event or a safe normalized receipt durably.
5. Return provider acknowledgement promptly according to provider requirements.
6. Process asynchronously.
7. Deduplicate by provider event/message identity.
8. Resolve or create contact identity.
9. Resolve or create conversation according to channel-specific rules.
10. Persist message and outbox event in a transaction.
11. Trigger assignment/automation/realtime consumers.
12. Record processing outcome and retryable failures.

Never acknowledge an event as successfully processed if it has not been durably accepted according to the provider's retry semantics.

## 5. Idempotency

Use a provider-scoped unique key. A possible uniqueness scope is:
`(channel_connection_id, provider_event_id)` for event receipts and `(channel_connection_id, provider_message_id)` for messages.

The exact key depends on provider semantics. Some providers deliver multiple event types for one message, so do not assume one universal identifier.

Handle:
- duplicate webhooks
- webhook retries
- out-of-order status events
- worker retries
- provider timeouts after successful send
- duplicate outbound command submissions

Use idempotency keys for outbound requests when supported. When the provider does not support idempotent sends, model uncertain outcomes and reconciliation rather than blindly resending.

## 6. Ordering and race conditions

A race condition occurs when concurrent operations interleave and produce an invalid result.

Potential cases:
- Two first messages create duplicate conversations.
- Two workers process the same webhook.
- Two agents claim the same conversation.
- Two assignment workers exceed agent capacity.
- Delivery status events arrive out of order.
- A message is stored after a later message.
- A conversation is resolved while a new inbound message arrives.

Controls:
- Unique constraints.
- Transactions.
- Optimistic version checks or row locks for contested aggregates.
- Idempotency records.
- Per-conversation ordered processing where needed.
- Monotonic/provider timestamp-aware delivery state transitions.
- Explicit conflict handling.
- Go race detector for in-process data races; note that it does not detect database/distributed races.

Do not use Go mutexes as the primary solution for distributed correctness. Multiple API/worker replicas require database- or broker-level coordination.

## 7. Outbox and Inbox

Transactional Outbox:
- Business data and outbox record commit in one database transaction.
- Publisher reads pending records.
- Publishing may happen more than once.
- Consumers must be idempotent.
- Track attempts, next retry, error category and processed timestamp.

Inbox/deduplication:
- Record consumed event ID and consumer identity.
- Ensure duplicate delivery does not repeat side effects.
- Retain records according to retry/replay and audit requirements.

## 8. Outbound flow

1. Agent or automation requests send.
2. Application validates tenant, conversation, permission and channel capability.
3. Persist outbound intent/idempotency record.
4. Worker sends through provider adapter.
5. Store provider response and external ID.
6. Process later delivery status webhooks.
7. Publish realtime updates.

Do not hold an HTTP request open while waiting for slow external providers unless a specific interaction requires synchronous semantics.

## 9. Message ordering

Use a server-assigned per-conversation sequence or another deterministic ordering mechanism. Do not rely exclusively on client clocks or webhook arrival time. Preserve provider timestamps separately.

Define how edits, deletes, reactions, read receipts and status updates affect the canonical timeline.

## 10. Attachments

- Store bytes in S3-compatible object storage.
- Store metadata and references in PostgreSQL.
- Validate file size, content type and actual file signature.
- Use malware scanning where appropriate.
- Use short-lived signed URLs and tenant authorization.
- Do not trust provider-provided URLs indefinitely.
- Avoid exposing raw storage keys.

## 11. Provider capability matrix

Maintain a versioned table for each provider:
- inbound text/media
- outbound text/media
- templates
- reactions
- edits/deletes
- read receipts
- delivery receipts
- interactive messages
- threading
- contact profile data
- OAuth/credential flow
- webhook verification
- rate limits
- regional/plan restrictions

Verify against current official provider docs before implementation. Never infer support from another provider.
