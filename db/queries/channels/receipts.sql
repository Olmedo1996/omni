-- Every query filters by tenant_id even though RLS filters too.

-- name: InsertReceipt :one
-- No row (sql.ErrNoRows) means the event was already received: a duplicate.
INSERT INTO webhook_receipts (id, tenant_id, connection_id, provider_event_id, kind, event, received_at, via_previous_token)
VALUES (@id, @tenant_id, @connection_id, @provider_event_id, @kind, @event, @now, @via_previous_token)
ON CONFLICT (tenant_id, connection_id, provider_event_id) DO NOTHING
RETURNING id;

-- name: LockReceipt :one
SELECT id, connection_id, kind, event, status
FROM webhook_receipts
WHERE tenant_id = @tenant_id AND id = @id
FOR UPDATE;

-- name: FinishReceipt :exec
UPDATE webhook_receipts
SET status = @status, outcome = @outcome, processed_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending';

-- name: ListTenantIDs :many
-- Global table (tenants has no RLS). Used by the retention job to visit each company.
SELECT id FROM tenants ORDER BY id;

-- name: PurgeReceipts :execrows
-- Retention: a finished receipt keeps the normalised event (personal data) only as long as a
-- provider could still replay it. Pending receipts are never touched. Batched.
DELETE FROM webhook_receipts
WHERE id IN (
    SELECT r.id FROM webhook_receipts r
    WHERE r.tenant_id = @tenant_id AND r.status <> 'pending' AND r.processed_at < @before::timestamptz
    ORDER BY r.processed_at
    LIMIT @batch::int
);

-- name: ReceiptSummary :one
-- Health of one connection: counters of the window and the last receipt ever.
SELECT
    count(*) FILTER (WHERE r.status = 'pending')   AS pending,
    count(*) FILTER (WHERE r.status = 'processed') AS processed,
    count(*) FILTER (WHERE r.status = 'discarded') AS discarded,
    count(*) FILTER (WHERE r.status = 'failed')    AS failed,
    count(*) FILTER (WHERE r.status = 'pending' AND r.received_at < @stale_before::timestamptz) AS stale_pending,
    -- 'epoch' stands for "never received" (sqlc cannot type a nullable subselect).
    COALESCE((SELECT max(l.received_at) FROM webhook_receipts l
      WHERE l.tenant_id = @tenant_id AND l.connection_id = @connection_id), 'epoch'::timestamptz)::timestamptz AS last_received_at
FROM webhook_receipts r
WHERE r.tenant_id = @tenant_id AND r.connection_id = @connection_id AND r.received_at >= @since::timestamptz;

-- name: ListReceipts :many
-- Newest first, keyset on (received_at, id). Never selects the event (personal data).
SELECT id, kind, status, outcome, provider_event_id, received_at, processed_at, replay_count
FROM webhook_receipts
WHERE tenant_id = @tenant_id AND connection_id = @connection_id
  AND (@status::text = '' OR status = @status::text)
  AND (@has_cursor::boolean = false OR (received_at, id) < (@after_received_at::timestamptz, @after_id::uuid))
ORDER BY received_at DESC, id DESC
LIMIT @page_size::int;

-- name: ReplayReceipt :one
-- Only a failed receipt goes back to pending; no row means it was not failed (or not there).
UPDATE webhook_receipts
SET status = 'pending', outcome = NULL, processed_at = NULL, replay_count = replay_count + 1
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND id = @id AND status = 'failed'
RETURNING replay_count;

-- name: ReceiptExists :one
SELECT EXISTS (
    SELECT 1 FROM webhook_receipts
    WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND id = @id
) AS found;

-- name: ScrubReceiptText :execrows
-- A message hidden by hand (spec 0066 §4.5): what the channel's receipts kept of it takes the
-- new text, and the mail's HTML goes.
UPDATE webhook_receipts SET event = jsonb_set(event #- '{email,html}', '{text}', to_jsonb(@text::text))
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND (event->>'message_id' = @message_id::text OR event->>'event_id' = @message_id::text)
  AND (event ? 'text' OR event ? 'email');

-- name: ReviewReceipts :many
-- A batch of the history review (spec 0066 §4.6): the next receipts after a cursor.
SELECT id, event FROM webhook_receipts
WHERE tenant_id = @tenant_id AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @max_rows
FOR UPDATE;

-- name: SetReviewedReceipt :exec
UPDATE webhook_receipts SET event = @event WHERE tenant_id = @tenant_id AND id = @id;
