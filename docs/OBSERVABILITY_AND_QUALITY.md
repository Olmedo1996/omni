# Observability, Error Tracking and Quality

## 1. Observability stack

- OpenTelemetry: instrumentation and context propagation.
- Sentry: exception/error tracking and release health.
- Prometheus: metrics.
- Grafana: dashboards and alerting.
- Loki: log aggregation.
- Tempo: distributed tracing backend.
- `log/slog`: structured Go logging.

Avoid duplicating the same telemetry in many tools without a clear ownership model.

## 2. Correlation identifiers

Distinguish:
- `request_id`: identifies one inbound request or job execution.
- `trace_id`: identifies a distributed trace across services/processes.
- `span_id`: identifies one operation within a trace.
- `conversation_id`: business entity identifier.
- `message_id`: business entity identifier.
- `tenant_id`: tenant context, subject to privacy/logging policy.
- `provider_event_id`: external event identity.

Use W3C Trace Context (`traceparent`) for distributed trace propagation. Generate/accept a request ID according to a documented trust policy. Do not use a request ID as a substitute for a trace.

Propagate context through:
- HTTP middleware.
- application calls.
- database operations where instrumented.
- outbox records.
- job payload/headers.
- provider requests where supported.
- websocket event metadata when appropriate.

## 3. Structured logs

Log:
- timestamp
- severity
- service
- environment
- version/release
- request_id
- trace_id
- span_id
- tenant reference only where safe
- module/operation
- error category/code
- duration
- retry count

Never log:
- passwords
- access/refresh tokens
- provider secrets
- full message content by default
- raw webhook payloads containing personal data
- signed URLs or private object paths

## 4. Sentry

Use Sentry for:
- unhandled exceptions
- recovered panics with context
- frontend runtime errors
- release/version tracking
- source maps for frontend builds
- performance sampling where appropriate

Configure scrubbing before production. Ensure trace IDs/request IDs are searchable or linked in event context. Avoid sending sensitive payloads.

## 5. Metrics

Initial metrics:
- HTTP request rate, latency and error rate.
- Database pool usage, query latency and transaction failures.
- Worker queue depth, processing latency, retries and dead letters.
- Webhook accepted/rejected/failed counts by provider.
- Message ingestion and outbound delivery latency.
- Provider rate-limit/error rates.
- WebSocket connections and delivery failures.
- Assignment wait time and queue age.
- AI token/cost/latency and retrieval quality where applicable.

Use bounded labels. Never use message IDs, contact IDs or other high-cardinality identifiers as metric labels.

## 6. Testing strategy

Backend:
- Domain unit tests.
- Application use-case tests.
- Repository integration tests with real PostgreSQL.
- Redis integration tests where used.
- Provider adapter contract tests with recorded/sanitized fixtures.
- Webhook signature tests.
- Concurrency/idempotency tests.
- Fuzz tests for parsers where useful.
- `go test -race ./...`.

Frontend:
- Component tests.
- Form validation tests.
- Router/search-param tests.
- Query cache and websocket synchronization tests.
- Accessibility checks.
- Playwright critical journeys.

System:
- Tenant isolation tests.
- Load/stress tests.
- Failure/recovery tests.
- Backup/restore drills.
- Contract compatibility checks.

## 7. Critical E2E journeys

- Create tenant and invite agent.
- Configure inbox/channel connection.
- Receive inbound message.
- Create or resolve contact identity.
- Create/reuse conversation.
- Assign to team/agent.
- Agent replies.
- Provider accepts outbound message.
- Delivery receipt updates timeline.
- Reopen resolved conversation on new inbound message.
- Duplicate webhook does not duplicate message.
- Tenant A cannot access Tenant B records.
- Worker restart does not lose accepted events.

## 8. CI quality gates

- Formatting.
- Linting/static analysis.
- Go unit tests.
- Go race tests at appropriate CI stage.
- Integration tests.
- Frontend lint/typecheck/tests.
- OpenAPI validation and generated-client drift check.
- Migration validation.
- Dependency and secret scanning.
- Build/container checks.
