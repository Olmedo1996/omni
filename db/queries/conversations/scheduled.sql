-- Spec 0083: replies scheduled to go at a later time.

-- name: InsertScheduled :one
INSERT INTO scheduled_messages (tenant_id, id, conversation_id, author_id, body, format, send_at, cancel_on_reply, client_id, created_at, updated_at)
VALUES (@tenant_id, @id, @conversation_id, @author_id, @body, @format, @send_at, @cancel_on_reply, @client_id, @now, @now)
ON CONFLICT (tenant_id, conversation_id, client_id) DO NOTHING
RETURNING *;

-- name: ScheduledByClientID :one
SELECT * FROM scheduled_messages WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND client_id = @client_id;

-- name: GetScheduled :one
SELECT * FROM scheduled_messages WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockScheduled :one
SELECT * FROM scheduled_messages WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ListScheduled :many
-- The pending ones and those that did not go in the last week, which stay until dismissed.
SELECT * FROM scheduled_messages
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id
  AND (status = 'pending' OR (status IN ('skipped', 'failed') AND send_at > @since))
ORDER BY send_at, id;

-- name: CountPendingScheduled :one
SELECT count(*) FROM scheduled_messages WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND status = 'pending';

-- name: UpdateScheduled :one
UPDATE scheduled_messages
SET body = @body, format = @format, send_at = @send_at, cancel_on_reply = @cancel_on_reply, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending' AND version = @version
RETURNING *;

-- name: FinishScheduled :one
UPDATE scheduled_messages
SET status = @status, reason = sqlc.narg(reason)::text, message_id = sqlc.narg(message_id)::uuid, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DueScheduled :many
-- The pending ones whose time came, the oldest first; SKIP LOCKED lets two runs share them.
SELECT id FROM scheduled_messages
WHERE tenant_id = @tenant_id AND status = 'pending' AND send_at <= @now
ORDER BY send_at, id
LIMIT @max
FOR UPDATE SKIP LOCKED;

-- name: RepliedSince :one
-- Whether the contact wrote in the conversation after a time.
SELECT EXISTS (
    SELECT 1 FROM messages
    WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND direction = 'incoming' AND created_at > @since
);
