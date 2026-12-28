-- Spec 0037: merging two contacts. Every query filters by tenant_id even though RLS filters
-- too. The caller holds FOR NO KEY UPDATE on both contacts (taken in id order).

-- name: MergeAwayContact :one
-- The merged contact: deleted, without email or phone (the kept one may take them) and
-- pointing to the kept one. No row: its version moved or it is deleted.
UPDATE contacts
SET merged_into_id = @kept_id, merged_at = @now::timestamptz,
    email = NULL, phone = NULL,
    deleted_at = @now::timestamptz, deleted_by = sqlc.narg('actor_id'),
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND version = @version AND deleted_at IS NULL
RETURNING *;

-- name: SetMergedContact :one
-- The kept contact after a merge or an undo: its fields and block. No row: its version moved
-- or it is deleted. A unique violation means another contact took the email or phone.
UPDATE contacts
SET name = @name, email = @email, phone = @phone,
    blocked_at = sqlc.narg('blocked_at'), blocked_by = sqlc.narg('blocked_by'), block_reason = sqlc.narg('block_reason'),
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND version = @version AND deleted_at IS NULL
RETURNING *;

-- name: UnmergeContact :one
-- Undo: the merged contact comes back with its fields and block. No row: it is no longer
-- merged into @kept_id (erased, or merged again after a restore that cannot happen).
UPDATE contacts
SET merged_into_id = NULL, merged_at = NULL, deleted_at = NULL, deleted_by = NULL,
    name = @name, email = @email, phone = @phone,
    blocked_at = sqlc.narg('blocked_at'), blocked_by = sqlc.narg('blocked_by'), block_reason = sqlc.narg('block_reason'),
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND merged_into_id = @kept_id AND erased_at IS NULL
RETURNING *;

-- name: ContactHoldsEmail :one
-- Whether a contact other than @other_than has the email (undo leaves a taken value empty).
SELECT EXISTS (SELECT 1 FROM contacts WHERE tenant_id = @tenant_id AND email = @email AND id <> @other_than)::bool;

-- name: ContactHoldsPhone :one
SELECT EXISTS (SELECT 1 FROM contacts WHERE tenant_id = @tenant_id AND id <> @other_than
    AND (phone = @phone OR phone_key = public.contact_phone_key(@phone)))::bool;

-- name: MoveIdentities :many
UPDATE contact_identities SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id
RETURNING id;

-- name: MoveIdentitiesByIDs :many
-- Undo: only those that are still on @from_id.
UPDATE contact_identities SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id AND id = ANY(@ids::uuid[])
RETURNING id, connection_id;

-- name: MoveNotes :many
UPDATE contact_notes SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id
RETURNING id;

-- name: MoveNotesByIDs :exec
UPDATE contact_notes SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id AND id = ANY(@ids::uuid[]);

-- name: CountNotes :one
SELECT count(*)::int FROM contact_notes WHERE tenant_id = @tenant_id AND contact_id = @contact_id;

-- name: InsertMerge :exec
-- A NULL actor is omni (spec 0065: automatic = true).
INSERT INTO contact_merges (id, tenant_id, kept_id, merged_id, actor_user_id, automatic, created_at, undo)
VALUES (@id, @tenant_id, @kept_id, @merged_id, sqlc.narg('actor_user_id'), @automatic, @now::timestamptz, @undo);

-- name: GetMergeForUpdate :one
SELECT * FROM contact_merges WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: LatestMergeOf :one
-- The newest merge of @merged_id into another contact (a repeated request answers with it).
SELECT * FROM contact_merges
WHERE tenant_id = @tenant_id AND merged_id = @merged_id AND undone_at IS NULL
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: ListUndoableMerges :many
-- The merges into @kept_id that can still be undone, newest first.
SELECT id, merged_id, actor_user_id, automatic, created_at FROM contact_merges
WHERE tenant_id = @tenant_id AND kept_id = @kept_id AND undo IS NOT NULL AND undone_at IS NULL
  AND created_at > @since::timestamptz
ORDER BY created_at DESC, id DESC;

-- name: MarkMergeUndone :one
-- Only one undo wins: the row must still be undoable.
UPDATE contact_merges SET undone_at = @now::timestamptz, undone_by = @undone_by, undo = NULL
WHERE tenant_id = @tenant_id AND id = @id AND undone_at IS NULL AND undo IS NOT NULL
  AND created_at > @since::timestamptz
RETURNING id;

-- name: ForgetMergeUndo :exec
-- Erasing a contact empties the undo data of its merges (it holds personal data).
UPDATE contact_merges SET undo = NULL
WHERE tenant_id = @tenant_id AND (kept_id = @contact_id OR merged_id = @contact_id) AND undo IS NOT NULL;

-- name: PurgeMergeUndo :execrows
-- The daily job: undo data older than the window goes.
UPDATE contact_merges SET undo = NULL
WHERE tenant_id = @tenant_id AND undo IS NOT NULL AND created_at < @before::timestamptz;

-- name: ListTenantIDsForMerges :many
-- The companies, for the daily job, which then works inside each one.
SELECT id FROM tenants ORDER BY id;
