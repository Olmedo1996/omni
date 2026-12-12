-- name: InsertNote :one
INSERT INTO contact_notes (id, tenant_id, contact_id, author_user_id, body, created_at)
VALUES (@id, @tenant_id, @contact_id, @author_user_id, @body, @now::timestamptz)
RETURNING *;

-- name: GetNote :one
SELECT * FROM contact_notes WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND id = @id;

-- name: ListNotes :many
SELECT * FROM contact_notes
WHERE tenant_id = @tenant_id AND contact_id = @contact_id
  AND (NOT @after_set::bool OR (created_at, id) < (@after_created_at::timestamptz, @after_id::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: UpdateNote :one
UPDATE contact_notes
SET body = @body, edited_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND id = @id
RETURNING *;

-- name: DeleteNote :execrows
DELETE FROM contact_notes WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND id = @id;

-- name: DeleteNotesByContact :exec
DELETE FROM contact_notes WHERE tenant_id = @tenant_id AND contact_id = @contact_id;
