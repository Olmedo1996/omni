-- Reading of providers omni pulls from (spec 0035: email by IMAP). Every query filters by
-- tenant_id even though RLS filters too.

-- name: EnsurePullStates :exec
-- One state row per active connection of the providers; existing rows are left alone.
INSERT INTO email_mailboxes (connection_id, tenant_id)
SELECT c.id, c.tenant_id FROM channel_connections c
WHERE c.tenant_id = @tenant_id AND c.status = 'active' AND c.provider = ANY(@providers::text[])
ON CONFLICT (connection_id) DO NOTHING;

-- name: ClaimPullStates :many
-- The due mailboxes of active connections whose credentials still work, locked so a
-- concurrent poll skips them, and leased by moving next_poll_at ahead.
UPDATE email_mailboxes m
SET next_poll_at = @lease_until::timestamptz, updated_at = @now::timestamptz
FROM (
    SELECT s.connection_id FROM email_mailboxes s
    JOIN channel_connections c ON c.tenant_id = s.tenant_id AND c.id = s.connection_id
    WHERE s.tenant_id = @tenant_id AND s.next_poll_at <= @now::timestamptz
      AND c.status = 'active' AND c.credentials_state = 'ok'
    ORDER BY s.next_poll_at
    LIMIT @max_rows::int
    FOR UPDATE OF s SKIP LOCKED
) due
WHERE m.tenant_id = @tenant_id AND m.connection_id = due.connection_id
RETURNING m.connection_id;

-- name: GetPullState :one
SELECT connection_id, uid_validity, next_uid, last_message_at, login_failures
FROM email_mailboxes
WHERE tenant_id = @tenant_id AND connection_id = @connection_id;

-- name: SavePullState :exec
-- The cursor never moves back within the same UIDVALIDITY.
UPDATE email_mailboxes
SET uid_validity = sqlc.narg(uid_validity),
    next_uid = CASE WHEN uid_validity IS NOT DISTINCT FROM sqlc.narg(uid_validity) AND next_uid IS NOT NULL
                    THEN GREATEST(next_uid, sqlc.narg(next_uid)) ELSE sqlc.narg(next_uid) END,
    last_message_at = COALESCE(sqlc.narg(last_message_at), last_message_at),
    login_failures = @login_failures,
    last_error = sqlc.narg(last_error),
    last_polled_at = @now::timestamptz,
    next_poll_at = @next_poll_at::timestamptz,
    updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND connection_id = @connection_id;
