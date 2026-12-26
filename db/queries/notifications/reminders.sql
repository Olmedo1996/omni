-- Spec 0052: reminders. Row level security limits every query to the company of the
-- transaction.

-- name: InsertReminder :one
-- A repeated client_id of the same person returns nothing; the caller reads the first one.
INSERT INTO reminders (id, tenant_id, conversation_id, user_id, created_by, due_at, note, only_if_no_reply,
                       status, armed_at, armed_seq, client_id, created_at, updated_at)
VALUES (@id, @tenant_id, @conversation_id, @user_id, @created_by, @due_at, @note, @only_if_no_reply,
        'pending', @now, @armed_seq, sqlc.narg('client_id'), @now, @now)
ON CONFLICT (tenant_id, user_id, client_id) WHERE client_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: GetReminderByClientID :one
SELECT * FROM reminders WHERE user_id = @user_id AND client_id = @client_id;

-- name: GetReminder :one
SELECT * FROM reminders WHERE id = @id;

-- name: LockReminder :one
SELECT * FROM reminders WHERE id = @id FOR UPDATE;

-- name: UpdateReminder :one
UPDATE reminders
SET due_at = @due_at, note = @note, status = @status, armed_at = @armed_at, armed_seq = @armed_seq,
    notified_at = sqlc.narg('notified_at'), done_at = sqlc.narg('done_at'), updated_at = @now
WHERE id = @id
RETURNING *;

-- name: DeleteReminder :execrows
DELETE FROM reminders WHERE id = @id;

-- name: ListConversationReminders :many
-- The reminders of a conversation that belong to the person or that the person set.
SELECT * FROM reminders
WHERE conversation_id = @conversation_id AND (user_id = @user_id OR created_by = @user_id)
ORDER BY status = 'done', due_at, id;

-- name: ListPersonReminders :many
-- "My reminders" pending or due: keyset on (due_at, id), soonest first.
SELECT * FROM reminders
WHERE user_id = @user_id AND status = @status
  AND (sqlc.narg('after_at')::timestamptz IS NULL
       OR (due_at, id) > (sqlc.narg('after_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY due_at, id
LIMIT @max;

-- name: ListPersonDoneReminders :many
-- "My reminders" done: keyset on (done_at, id), newest first.
SELECT * FROM reminders
WHERE user_id = @user_id AND status = 'done'
  AND (sqlc.narg('after_at')::timestamptz IS NULL
       OR (done_at, id) < (sqlc.narg('after_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY done_at DESC, id DESC
LIMIT @max;

-- name: CountPendingReminders :one
-- The pending reminders of a person, in all and in one conversation (§5.2).
SELECT count(*) AS total,
       count(*) FILTER (WHERE conversation_id = @conversation_id) AS in_conversation
FROM reminders WHERE user_id = @user_id AND status = 'pending';

-- name: ClaimDueReminders :many
-- The pending reminders whose time came, locked; a second worker skips them (§6).
SELECT * FROM reminders
WHERE status = 'pending' AND due_at <= @now
ORDER BY due_at, id
LIMIT @max
FOR UPDATE SKIP LOCKED;

-- name: DeleteOldReminders :execrows
DELETE FROM reminders WHERE status IN ('done', 'cancelled') AND updated_at < @before;
