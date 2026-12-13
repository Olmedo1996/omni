-- Spec 0017: diagnostics and replay of webhook receipts.
-- replay_count is how many times an administrator re-queued the receipt; the index serves
-- the per-connection list (newest first) and the health summary.

-- +goose Up
ALTER TABLE webhook_receipts ADD COLUMN replay_count integer NOT NULL DEFAULT 0 CHECK (replay_count >= 0);
CREATE INDEX webhook_receipts_connection_recent ON webhook_receipts (tenant_id, connection_id, received_at DESC, id DESC);

-- +goose Down
DROP INDEX webhook_receipts_connection_recent;
ALTER TABLE webhook_receipts DROP COLUMN replay_count;
