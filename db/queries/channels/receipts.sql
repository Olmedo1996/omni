-- Every query filters by tenant_id even though RLS filters too.

-- name: InsertReceipt :one
-- No row (sql.ErrNoRows) means the event was already received: a duplicate.
INSERT INTO webhook_receipts (id, tenant_id, connection_id, provider_event_id, kind, event, received_at)
VALUES (@id, @tenant_id, @connection_id, @provider_event_id, @kind, @event, @now)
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
