-- Every query filters by tenant_id even though RLS filters too.

-- name: InsertInbox :exec
INSERT INTO inboxes (id, tenant_id, connection_id, name, reply_policy, reopen_window_days,
                     sender_name_style, business_name, created_by, created_at, updated_at,
                     auto_assign, auto_assign_max_per_agent)
VALUES (@id, @tenant_id, @connection_id, @name, @reply_policy, @reopen_window_days,
        @sender_name_style, @business_name, @created_by, @now::timestamptz, @now::timestamptz,
        @auto_assign, sqlc.narg(auto_assign_max_per_agent)::smallint);

-- name: GetInbox :one
SELECT i.*, (SELECT count(*) FROM inbox_members m WHERE m.tenant_id = i.tenant_id AND m.inbox_id = i.id) AS member_count
FROM inboxes i
WHERE i.tenant_id = @tenant_id AND i.id = @id;

-- name: GetInboxForUpdate :one
-- Takes the row lock: archive and reconnect serialise on it (spec 0008 §6).
SELECT * FROM inboxes WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: GetInboxForAssignment :one
-- Spec 0027: automatic assignments of one inbox take turns on this lock, so each one reads
-- the limit and the loads the one before left. NO KEY UPDATE lets new conversations of
-- the inbox (their foreign key takes KEY SHARE) arrive meanwhile.
SELECT * FROM inboxes WHERE tenant_id = @tenant_id AND id = @id FOR NO KEY UPDATE;

-- name: GetInboxForShare :one
-- Adding members only needs the inbox not to be archived meanwhile.
SELECT * FROM inboxes WHERE tenant_id = @tenant_id AND id = @id FOR SHARE;

-- name: GetInboxByConnection :one
SELECT * FROM inboxes WHERE tenant_id = @tenant_id AND connection_id = @connection_id;

-- name: ListInboxesAdmin :many
SELECT i.*, (SELECT count(*) FROM inbox_members m WHERE m.tenant_id = i.tenant_id AND m.inbox_id = i.id) AS member_count
FROM inboxes i
WHERE i.tenant_id = @tenant_id AND (@include_archived::boolean OR i.archived_at IS NULL)
ORDER BY lower(i.name), i.id;

-- name: ListInboxesForUser :many
SELECT i.*, (SELECT count(*) FROM inbox_members m WHERE m.tenant_id = i.tenant_id AND m.inbox_id = i.id) AS member_count
FROM inboxes i
JOIN inbox_members me ON me.tenant_id = i.tenant_id AND me.inbox_id = i.id AND me.user_id = @user_id
WHERE i.tenant_id = @tenant_id AND i.archived_at IS NULL
ORDER BY lower(i.name), i.id;

-- name: UpdateInbox :one
-- No row: the version is stale or the inbox is archived or gone.
UPDATE inboxes
SET name = @name, reply_policy = @reply_policy, reopen_window_days = @reopen_window_days,
    sender_name_style = @sender_name_style, business_name = @business_name,
    silence_alert_hours = sqlc.narg(silence_alert_hours)::smallint,
    auto_assign = @auto_assign, auto_assign_max_per_agent = sqlc.narg(auto_assign_max_per_agent)::smallint,
    incoming_file_kinds = @incoming_file_kinds::text[],
    human_agent_tag = @human_agent_tag, comments_enabled = @comments_enabled,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND version = @version AND archived_at IS NULL
RETURNING *;

-- name: ArchiveInbox :execrows
-- 0 rows: it was already archived (idempotent).
UPDATE inboxes
SET archived_at = @now::timestamptz, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND archived_at IS NULL;

-- name: CountActiveInboxes :one
SELECT count(*) FROM inboxes WHERE tenant_id = @tenant_id AND archived_at IS NULL;

-- name: AutoAssignInboxIDs :many
-- Spec 0027: the inboxes that assign automatically (the sweep).
SELECT id FROM inboxes WHERE tenant_id = @tenant_id AND auto_assign AND archived_at IS NULL ORDER BY id;
