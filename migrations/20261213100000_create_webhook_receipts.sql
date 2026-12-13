-- Spec 0010: durable receipt of every inbound provider event (module channels). One row per
-- (connection, provider event id): the unique index is what makes a repeated webhook a
-- no-op, whichever process receives it. The row is written in the same transaction that
-- enqueues the job that processes it (ADR-0008).
--
-- `event` holds the normalised event (no raw payload, no credentials). It contains the text
-- of a message, so it is personal data: a retention purge arrives with spec 0017.

-- +goose Up
CREATE TABLE webhook_receipts (
    id                uuid        PRIMARY KEY,           -- UUIDv7 generated in Go
    tenant_id         uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    connection_id     uuid        NOT NULL,
    provider_event_id text        NOT NULL CHECK (char_length(provider_event_id) BETWEEN 1 AND 255),
    kind              text        NOT NULL CHECK (kind IN ('message', 'status', 'echo', 'reaction')),
    event             jsonb       NOT NULL,
    status            text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processed', 'discarded', 'failed')),
    outcome           text        NULL CHECK (char_length(outcome) <= 64),
    received_at       timestamptz NOT NULL DEFAULT now(),
    processed_at      timestamptz NULL,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id),
    CONSTRAINT webhook_receipts_state CHECK ((status = 'pending') = (processed_at IS NULL AND outcome IS NULL))
);
-- The idempotency key. Not partial: a receipt is never deleted while it is the proof.
CREATE UNIQUE INDEX webhook_receipts_event ON webhook_receipts (tenant_id, connection_id, provider_event_id);
-- Receipts waiting to be processed or retried (monitoring, replay).
CREATE INDEX webhook_receipts_pending ON webhook_receipts (tenant_id, received_at) WHERE status = 'pending';

ALTER TABLE webhook_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webhook_receipts
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE webhook_receipts;
