-- Spec 0043 (part 2): outgoing webhooks. Every query runs under the company of the context
-- (RLS), except ListTenantIDs for the daily purge.

-- name: InsertWebhook :one
INSERT INTO webhooks (id, tenant_id, name, url, events, inbox_ids, secret_enc, key_id, status, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @url, @events, @inbox_ids, @secret_enc, @key_id, 'active', @created_by, @now, @now)
RETURNING *;

-- name: ListWebhooks :many
SELECT * FROM webhooks ORDER BY created_at, id LIMIT 100;

-- name: CountWebhooks :one
SELECT count(*) FROM webhooks;

-- name: GetWebhook :one
SELECT * FROM webhooks WHERE id = @id;

-- name: LockWebhook :one
SELECT * FROM webhooks WHERE id = @id FOR UPDATE;

-- name: UpdateWebhook :one
UPDATE webhooks SET name = @name, url = @url, events = @events, inbox_ids = @inbox_ids,
  version = version + 1, updated_at = @now
WHERE id = @id AND version = @version
RETURNING *;

-- name: DeleteWebhook :execrows
DELETE FROM webhooks WHERE id = @id;

-- name: RotateSecret :one
UPDATE webhooks SET prev_secret_enc = secret_enc, prev_key_id = key_id, prev_until = @prev_until,
  secret_enc = @secret_enc, key_id = @key_id, version = version + 1, updated_at = @now
WHERE id = @id AND version = @version
RETURNING *;

-- name: SetStatus :one
UPDATE webhooks SET status = @status, paused_at = @paused_at, failing_since = @failing_since,
  version = version + 1, updated_at = @now
WHERE id = @id
RETURNING *;

-- name: SetFailingSince :exec
UPDATE webhooks SET failing_since = @failing_since WHERE id = @id;

-- name: Subscribed :many
-- The active webhooks that hear an event.
SELECT id, inbox_ids FROM webhooks WHERE status = 'active' AND @event::text = ANY (events);

-- name: InsertDelivery :one
INSERT INTO webhook_deliveries (id, tenant_id, webhook_id, event, body, status, next_attempt_at, created_at, updated_at)
VALUES (@id, @tenant_id, @webhook_id, @event, @body, 'pending', @now, @now, @now)
RETURNING *;

-- name: GetDelivery :one
SELECT * FROM webhook_deliveries WHERE id = @id;

-- name: LockDelivery :one
SELECT * FROM webhook_deliveries WHERE id = @id FOR UPDATE;

-- name: ListDeliveries :many
SELECT * FROM webhook_deliveries
WHERE webhook_id = @webhook_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @lim;

-- name: LastDeliveries :many
-- The newest delivery of each webhook, for the list.
SELECT DISTINCT ON (webhook_id) * FROM webhook_deliveries
ORDER BY webhook_id, created_at DESC, id DESC;

-- name: RecordAttempt :one
-- The result of one try, only if the delivery is still at that try of that round.
UPDATE webhook_deliveries SET attempts = attempts + 1, status = @status, last_status_code = @code,
  last_duration_ms = @duration_ms, last_error = @error, next_attempt_at = @next_attempt_at,
  delivered_at = @delivered_at, updated_at = @now
WHERE id = @id AND round = @round AND attempts = @attempts AND status = 'pending'
RETURNING *;

-- name: Redeliver :one
UPDATE webhook_deliveries SET status = 'pending', round = round + 1, attempts = 0, next_attempt_at = @now, updated_at = @now
WHERE id = @id AND status <> 'pending'
RETURNING *;

-- name: ListTenantIDs :many
SELECT id FROM tenants ORDER BY id;

-- name: PurgeDeliveries :execrows
DELETE FROM webhook_deliveries d WHERE d.id IN (
  SELECT x.id FROM webhook_deliveries x WHERE x.created_at < @before AND x.status <> 'pending' LIMIT 5000);
