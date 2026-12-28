-- name: InsertAttachment :one
INSERT INTO attachments (id, tenant_id, conversation_id, visitor_id, message_id, position, uploaded_by_type,
                         uploaded_by_id, kind, filename, content_type, size_bytes, sha256, status, failure_reason,
                         provider_media_ref, created_at, updated_at)
VALUES (@id, @tenant_id, sqlc.narg(conversation_id), sqlc.narg(visitor_id), sqlc.narg(message_id),
        sqlc.narg(position)::smallint, @uploaded_by_type, sqlc.narg(uploaded_by_id), @kind, @filename,
        @content_type, @size_bytes, sqlc.narg(sha256), @status, sqlc.narg(failure_reason),
        sqlc.narg(provider_media_ref), @now::timestamptz, @now::timestamptz)
RETURNING *;

-- name: GetAttachment :one
SELECT * FROM attachments WHERE tenant_id = @tenant_id AND id = @id;

-- name: LinkAttachments :many
-- Ties uploads to a message, in the order given. A row that is not a ready upload of this
-- person, for this conversation (or this visitor before it existed), is left out: the
-- caller compares the count. The row lock makes a second send with the same upload wait
-- and then find it taken.
UPDATE attachments a
SET message_id = @message_id, conversation_id = @conversation_id, position = (x.ord - 1)::smallint,
    updated_at = @now::timestamptz
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS x(id, ord)
WHERE a.tenant_id = @tenant_id AND a.id = x.id AND a.message_id IS NULL AND a.status = 'ready'
  AND a.uploaded_by_type = @uploaded_by_type AND a.uploaded_by_id = @uploaded_by_id
  AND (a.conversation_id = @conversation_id
       OR (a.conversation_id IS NULL AND a.visitor_id = sqlc.narg(visitor_id)::uuid))
RETURNING a.id;

-- name: ListByMessages :many
SELECT * FROM attachments
WHERE tenant_id = @tenant_id AND message_id = ANY(@message_ids::uuid[])
ORDER BY message_id, position;

-- name: MarkReady :execrows
UPDATE attachments
SET status = 'ready', kind = @kind, content_type = @content_type, size_bytes = @size_bytes, sha256 = @sha256,
    filename = @filename, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending';

-- name: MarkFailed :execrows
UPDATE attachments
SET status = 'failed', failure_reason = @failure_reason, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'pending';

-- name: SetProviderMessageID :exec
UPDATE attachments
SET provider_message_id = @provider_message_id, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND provider_message_id IS NULL;

-- name: DeleteUnsent :execrows
-- Uploads never sent. SKIP LOCKED leaves alone a row a send is tying to its message now.
DELETE FROM attachments
WHERE id IN (SELECT u.id FROM attachments u
             WHERE u.tenant_id = @tenant_id AND u.message_id IS NULL AND u.created_at < @before::timestamptz
             ORDER BY u.created_at
             LIMIT @max_rows
             FOR UPDATE SKIP LOCKED);

-- name: DeleteForMessage :execrows
-- The files of a message the team took back (spec 0055); the trigger queues their removal
-- from the storage.
DELETE FROM attachments WHERE tenant_id = @tenant_id AND message_id = @message_id;

-- name: ListTenantIDs :many
SELECT id FROM tenants ORDER BY id;

-- name: ListDeletions :many
SELECT storage_key FROM attachment_deletions ORDER BY created_at LIMIT @max_rows;

-- name: DeleteDeletion :exec
DELETE FROM attachment_deletions WHERE storage_key = @storage_key;

-- name: SentFileExists :one
-- A provider's state for a file sent as part of a message (spec 0029 §6): only the first
-- file's id is the message's own, the others are known here.
SELECT EXISTS (SELECT 1 FROM attachments WHERE tenant_id = @tenant_id AND provider_message_id = @provider_message_id);

-- name: DeleteFilesOfMessage :execrows
-- Files of a message a person hid by hand (spec 0066 §4.5); the trigger queues their removal
-- from the storage, and what the AI read of them goes with them.
DELETE FROM attachments WHERE tenant_id = @tenant_id AND message_id = @message_id AND id = ANY(@ids::uuid[]);
