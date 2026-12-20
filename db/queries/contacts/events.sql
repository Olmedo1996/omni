-- contact_events is append-only for the application user: only INSERT and SELECT.
-- fields holds field names, never values.

-- name: InsertEvent :exec
INSERT INTO contact_events (id, tenant_id, contact_id, kind, fields, actor_user_id, other_contact_id, merge_id, created_at)
VALUES (@id, @tenant_id, @contact_id, @kind, @fields, @actor_user_id, sqlc.narg('other_contact_id'), sqlc.narg('merge_id'), @now::timestamptz);

-- name: ListEvents :many
SELECT * FROM contact_events
WHERE tenant_id = @tenant_id AND contact_id = @contact_id
  AND (NOT @after_set::bool OR (created_at, id) < (@after_created_at::timestamptz, @after_id::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;
