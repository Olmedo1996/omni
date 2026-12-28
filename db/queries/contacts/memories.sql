-- Spec 0064: what the AI remembers of a contact.

-- name: ListMemories :many
SELECT * FROM contact_memories
WHERE tenant_id = @tenant_id AND contact_id = @contact_id
ORDER BY created_at, id;

-- name: GetMemory :one
SELECT * FROM contact_memories WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND id = @id;

-- name: InsertMemory :one
INSERT INTO contact_memories (id, tenant_id, contact_id, text, source, updated_by, conversation_id, created_at, updated_at)
VALUES (@id, @tenant_id, @contact_id, @text, @source, sqlc.narg('updated_by')::uuid, sqlc.narg('conversation_id')::uuid, @now::timestamptz, @now::timestamptz)
RETURNING *;

-- name: UpdateMemory :one
-- A person's edit (source becomes 'person') or the AI's change of its own memory; the
-- version must match.
UPDATE contact_memories
SET text = @text, source = @source, updated_by = sqlc.narg('updated_by')::uuid,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND id = @id AND version = @expected_version::int
RETURNING *;

-- name: DeleteMemory :execrows
DELETE FROM contact_memories WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND id = @id;

-- name: DeleteAIMemory :execrows
-- The AI removes one of its own memories at the version it read.
DELETE FROM contact_memories
WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND id = @id AND source = 'ai' AND version = @expected_version::int;

-- name: TrimAIMemories :execrows
-- Keeps the contact at @keep memories at most by removing the AI's oldest.
WITH counted AS (
    SELECT count(*)::int AS n FROM contact_memories c
    WHERE c.tenant_id = @tenant_id AND c.contact_id = @contact_id
), oldest AS (
    SELECT o.id FROM contact_memories o
    WHERE o.tenant_id = @tenant_id AND o.contact_id = @contact_id AND o.source = 'ai'
    ORDER BY o.created_at, o.id
    LIMIT GREATEST(0, (SELECT n FROM counted) - @keep::int)
)
DELETE FROM contact_memories d
WHERE d.tenant_id = @tenant_id AND d.id IN (SELECT id FROM oldest);

-- name: DeleteMemoriesByContact :exec
DELETE FROM contact_memories WHERE tenant_id = @tenant_id AND contact_id = @contact_id;

-- name: MoveMemories :many
UPDATE contact_memories SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id
RETURNING id;

-- name: MoveMemoriesByIDs :exec
UPDATE contact_memories SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id AND id = ANY(@ids::uuid[]);
