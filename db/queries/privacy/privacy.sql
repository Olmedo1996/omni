-- name: GetPrivacySettings :one
SELECT * FROM privacy_settings WHERE tenant_id = @tenant_id;

-- name: UpsertPrivacySettings :one
-- No row: the version moved (409 version_conflict). Version 0 creates the row.
INSERT INTO privacy_settings (tenant_id, rules, custom, version, updated_by, updated_at)
VALUES (@tenant_id, @rules::text[], @custom::jsonb, 1, @updated_by, @now::timestamptz)
ON CONFLICT (tenant_id) DO UPDATE
SET rules = EXCLUDED.rules, custom = EXCLUDED.custom, version = privacy_settings.version + 1,
    updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at
WHERE privacy_settings.version = @version
RETURNING *;

-- name: InsertPrivacyReview :one
INSERT INTO privacy_reviews (id, tenant_id, status, stage, requested_by, created_at, updated_at)
VALUES (@id, @tenant_id, 'running', 'messages', sqlc.narg(requested_by)::uuid, @now, @now)
RETURNING *;

-- name: LatestPrivacyReview :one
SELECT * FROM privacy_reviews WHERE tenant_id = @tenant_id ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: LockPrivacyReview :one
SELECT * FROM privacy_reviews WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: AdvancePrivacyReview :one
-- One batch done: where the review is now and what it changed so far.
UPDATE privacy_reviews SET stage = @stage, cursor_id = sqlc.narg(cursor_id)::uuid,
    scanned = scanned + @scanned::integer, changed = changed + @changed::integer,
    changed_other = changed_other + @changed_other::integer, updated_at = @now::timestamptz,
    status = CASE WHEN @stage = 'done' THEN 'done' ELSE status END,
    finished_at = CASE WHEN @stage = 'done' THEN @now::timestamptz ELSE finished_at END
WHERE tenant_id = @tenant_id AND id = @id AND status = 'running'
RETURNING *;

-- name: FailPrivacyReview :exec
-- A running review whose job gave up: a new one may start.
UPDATE privacy_reviews SET status = 'failed', finished_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'running';

-- Spec 0085: retention.

-- name: GetRetention :one
SELECT * FROM retention_settings WHERE tenant_id = @tenant_id;

-- name: InsertRetention :one
INSERT INTO retention_settings (tenant_id, conversations_days, files_days, keep_tag, version, updated_by, updated_at)
VALUES (@tenant_id, sqlc.narg(conversations_days)::smallint, sqlc.narg(files_days)::smallint, sqlc.narg(keep_tag)::text, 1, @user_id, @now)
ON CONFLICT (tenant_id) DO NOTHING
RETURNING *;

-- name: UpdateRetention :one
UPDATE retention_settings
SET conversations_days = sqlc.narg(conversations_days)::smallint, files_days = sqlc.narg(files_days)::smallint,
    keep_tag = sqlc.narg(keep_tag)::text, version = version + 1, updated_by = @user_id, updated_at = @now
WHERE tenant_id = @tenant_id AND version = @version
RETURNING *;

-- name: RecordRetentionRun :exec
UPDATE retention_settings SET last_run_at = @now, last_conversations = @conversations, last_files = @files
WHERE tenant_id = @tenant_id;

-- name: ListTenantIDs :many
-- Runs without a company: tenants is global, and each company then reads its own retention.
SELECT id FROM tenants ORDER BY id;
