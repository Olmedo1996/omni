-- Spec 0023: health of connections, rotation of the webhook token and re-encryption.
-- Every query filters by tenant_id even though RLS filters too.

-- name: ListTenantIDs :many
-- The companies, for the global jobs that then work inside each one (tx.WithoutTenant).
SELECT id FROM tenants ORDER BY id;

-- name: ClaimHealthCheck :one
-- Spec 0023 §6: one check per connection at a time. No row: another check holds a claim
-- younger than @stale_before. The row comes back with the claim, to save against it.
-- A first row is due at @now: the default now() of the column is the time the transaction
-- started, later than @now, and would make the first check skip the provider.
INSERT INTO connection_health (connection_id, tenant_id, check_started_at, next_check_at, updated_at)
VALUES (@connection_id, @tenant_id, @now::timestamptz, @now::timestamptz, @now::timestamptz)
ON CONFLICT (connection_id) DO UPDATE SET check_started_at = EXCLUDED.check_started_at
WHERE connection_health.check_started_at IS NULL OR connection_health.check_started_at < @stale_before::timestamptz
RETURNING state, reasons, provider_flags, provider, checked_at, check_started_at, next_check_at,
          unknown_streak, notified_state, alerted_problem;

-- name: SaveHealth :one
-- No row: the claim was taken over meanwhile; nothing of this check is kept. A check asked
-- while this one ran ("check now", new credentials) moved next_check_at away from
-- @read_next_check_at: it is kept, and again says to check once more.
UPDATE connection_health
SET state = @state, reasons = @reasons::jsonb, provider = @provider::jsonb, provider_flags = @provider_flags::jsonb,
    checked_at = sqlc.narg('checked_at')::timestamptz, evaluated_at = @now::timestamptz, check_started_at = NULL,
    next_check_at = CASE WHEN next_check_at <> @read_next_check_at::timestamptz
                         THEN LEAST(next_check_at, @next_check_at::timestamptz)
                         ELSE @next_check_at::timestamptz END,
    unknown_streak = @unknown_streak,
    notified_state = sqlc.narg('notified_state'), alerted_problem = @alerted_problem, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND check_started_at = @claimed::timestamptz
RETURNING (next_check_at <> @next_check_at::timestamptz)::boolean AS again;

-- name: ReleaseHealthClaim :execrows
UPDATE connection_health SET check_started_at = NULL
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND check_started_at = @claimed::timestamptz;

-- name: GetHealth :one
SELECT state, reasons, provider, checked_at, evaluated_at, next_check_at, check_requested_at, check_started_at
FROM connection_health
WHERE tenant_id = @tenant_id AND connection_id = @connection_id;

-- name: ListHealthStates :many
SELECT connection_id, state FROM connection_health
WHERE tenant_id = @tenant_id AND connection_id = ANY(@ids::uuid[]);

-- name: RequestHealthCheck :execrows
-- "Check now": the next job asks the provider. 0 rows: asked less than a minute ago.
INSERT INTO connection_health (connection_id, tenant_id, next_check_at, check_requested_at, updated_at)
VALUES (@connection_id, @tenant_id, @now::timestamptz, @now::timestamptz, @now::timestamptz)
ON CONFLICT (connection_id) DO UPDATE
SET next_check_at = EXCLUDED.next_check_at, check_requested_at = EXCLUDED.check_requested_at, updated_at = EXCLUDED.updated_at
WHERE connection_health.check_requested_at IS NULL OR connection_health.check_requested_at <= @asked_before::timestamptz;

-- name: QueueHealthCheck :exec
-- New credentials or a new webhook registration: the next job asks the provider.
INSERT INTO connection_health (connection_id, tenant_id, next_check_at, updated_at)
VALUES (@connection_id, @tenant_id, @now::timestamptz, @now::timestamptz)
ON CONFLICT (connection_id) DO UPDATE SET next_check_at = EXCLUDED.next_check_at, updated_at = EXCLUDED.updated_at;

-- name: ListHealthDue :many
-- The active connections to evaluate: never evaluated, evaluated before @evaluated_before,
-- or whose provider check is due. Oldest first.
SELECT c.id FROM channel_connections c
LEFT JOIN connection_health h ON h.connection_id = c.id
WHERE c.tenant_id = @tenant_id AND c.status = 'active'
  AND (h.connection_id IS NULL OR h.evaluated_at IS NULL OR h.evaluated_at <= @evaluated_before::timestamptz
       OR h.next_check_at <= @now::timestamptz)
ORDER BY h.evaluated_at NULLS FIRST, c.id
LIMIT @lim;

-- name: RotateWebhookToken :execrows
-- Spec 0023 §4: the new token becomes current and the old one previous until @prev_until.
-- Both blobs are sealed again with the active key. 0 rows: the token changed since it was
-- read (another rotation) or the connection is not active.
UPDATE channel_connections
SET webhook_token_prev_hash = webhook_token_hash, webhook_token_prev_until = @prev_until::timestamptz,
    webhook_token_hash = @new_hash, webhook_token_enc = @webhook_token_enc, credentials_enc = @credentials_enc,
    key_id = @key_id, credentials_version = credentials_version + 1,
    webhook_state = NULL, webhook_state_code = NULL, webhook_state_at = NULL, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active' AND webhook_token_hash = @current_hash;

-- name: ClearPreviousToken :execrows
-- The previous token stops working: a webhook came with the new one, or its time is up.
UPDATE channel_connections
SET webhook_token_prev_hash = NULL, webhook_token_prev_until = NULL, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND webhook_token_prev_hash IS NOT NULL
  AND (@clear_all::boolean OR webhook_token_prev_until <= @now::timestamptz);

-- name: GetPreviousTokenUntil :one
SELECT webhook_token_prev_until FROM channel_connections
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListStaleKeyConnections :many
-- Re-encryption (spec 0023 §4): active connections sealed with another key than the active
-- one. Rows another transaction holds are skipped and done on the next pass.
SELECT id, credentials_enc, webhook_token_enc, key_id, credentials_version
FROM channel_connections
WHERE tenant_id = @tenant_id AND status = 'active' AND key_id <> @current_key_id
ORDER BY id
LIMIT @lim
FOR UPDATE SKIP LOCKED;

-- name: ResealConnection :execrows
UPDATE channel_connections
SET credentials_enc = @credentials_enc, webhook_token_enc = @webhook_token_enc, key_id = @key_id, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND key_id = @old_key_id AND credentials_version = @version;
