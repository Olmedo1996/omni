-- Every query filters by tenant_id even though RLS filters too. The write queries of a
-- contact that changes its state bump version, so a PATCH with a stale If-Match fails.

-- name: InsertContact :one
-- No row (pgx.ErrNoRows): another transaction already holds that email or phone (the
-- partial unique indexes), or the id. The caller reads the winner. ON CONFLICT without a
-- target covers both indexes but does not say which one collided.
INSERT INTO contacts (id, tenant_id, name, email, phone, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @email, @phone, @created_by, @now::timestamptz, @now::timestamptz)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetContact :one
SELECT * FROM contacts WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetContactForUpdate :one
-- FOR NO KEY UPDATE: nobody else changes the row until this transaction ends, but notes,
-- events and identities can still be added (they take FOR KEY SHARE on it).
SELECT * FROM contacts WHERE tenant_id = @tenant_id AND id = @id FOR NO KEY UPDATE;

-- name: GetContactForShare :one
-- Pure reads only (IsBlocked, Get): never follow it with an UPDATE of the same row.
SELECT * FROM contacts WHERE tenant_id = @tenant_id AND id = @id FOR SHARE;

-- name: FindContactByPhoneForUpdate :one
-- Includes deleted contacts: they keep their phone. Any form of the number matches (spec
-- 0065 §5.1); the one written the same way wins, then the oldest.
SELECT * FROM contacts
WHERE tenant_id = @tenant_id AND (phone = @phone OR phone_key = public.contact_phone_key(@phone))
ORDER BY (phone = @phone) DESC, created_at, id
LIMIT 1
FOR NO KEY UPDATE;

-- name: FindContactByEmailForUpdate :one
SELECT * FROM contacts WHERE tenant_id = @tenant_id AND email = @email FOR NO KEY UPDATE;

-- name: FindContactByPhone :one
SELECT * FROM contacts
WHERE tenant_id = @tenant_id AND (phone = @phone OR phone_key = public.contact_phone_key(@phone))
ORDER BY (phone = @phone) DESC, created_at, id
LIMIT 1;

-- name: FindContactByEmail :one
SELECT * FROM contacts WHERE tenant_id = @tenant_id AND email = @email;

-- name: UpdateContact :one
-- No row: the version moved (409 version_conflict). A unique violation (23505) means
-- another contact has that email or phone.
UPDATE contacts
SET name = @name, email = @email, phone = @phone, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND version = @version AND deleted_at IS NULL
RETURNING *;

-- name: SetContactNameIfEmpty :exec
UPDATE contacts
SET name = @name, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND name IS NULL AND erased_at IS NULL;

-- name: BlockContact :one
-- No row: already blocked, deleted or erased.
UPDATE contacts
SET blocked_at = @now::timestamptz, blocked_by = @blocked_by, block_reason = @block_reason,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND blocked_at IS NULL AND deleted_at IS NULL
RETURNING *;

-- name: UnblockContact :one
UPDATE contacts
SET blocked_at = NULL, blocked_by = NULL, block_reason = NULL,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND blocked_at IS NOT NULL AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteContact :one
-- No row: it was already deleted.
UPDATE contacts
SET deleted_at = @now::timestamptz, deleted_by = @deleted_by, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: RestoreContact :one
-- No row: it was not deleted, or it is erased (erasing is irreversible).
UPDATE contacts
SET deleted_at = NULL, deleted_by = NULL, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NOT NULL AND erased_at IS NULL
  AND merged_into_id IS NULL
RETURNING *;

-- name: RestoreContactByMessage :one
-- A deleted contact that writes again comes back, unless it is blocked or erased.
UPDATE contacts
SET deleted_at = NULL, deleted_by = NULL, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
  AND deleted_at IS NOT NULL AND blocked_at IS NULL AND erased_at IS NULL AND merged_into_id IS NULL
RETURNING *;

-- name: EraseContact :one
-- Removes the personal data and leaves the contact deleted and unblocked (the CHECK
-- contacts_erased_is_empty). The caller deletes its notes and identities in the same
-- transaction. No row: already erased.
UPDATE contacts
SET name = NULL, email = NULL, phone = NULL, custom_attributes = '{}',
    blocked_at = NULL, blocked_by = NULL, block_reason = NULL,
    deleted_at = COALESCE(deleted_at, @now::timestamptz), deleted_by = COALESCE(deleted_by, @erased_by),
    erased_at = @now::timestamptz, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND erased_at IS NULL
RETURNING *;

-- name: ListContactsByName :many
-- Keyset pagination in two explicit branches. The order is (name IS NULL, lower(name) in
-- "C" collation, id): contacts without a name go last. Comparing a row with NULL is never
-- true, so the cursor says whether the last row had a name. @q_pattern is the lower-case
-- search escaped for LIKE (backslash), @q_digits the same for the phone, both NULL when
-- there is no search. sort_key is the key of the cursor, computed by PostgreSQL so that Go and
-- the database never disagree on how a name is lower-cased.
SELECT sqlc.embed(contacts), COALESCE(lower(name), '')::text AS sort_key FROM contacts
WHERE tenant_id = @tenant_id
  AND (deleted_at IS NOT NULL) = @deleted::bool
  AND merged_into_id IS NULL -- spec 0037: a merged contact is reached through the one it joined
  AND (sqlc.narg('blocked')::bool IS NULL OR (blocked_at IS NOT NULL) = sqlc.narg('blocked')::bool)
  AND (sqlc.narg('q_pattern')::text IS NULL
       OR lower(name) LIKE sqlc.narg('q_pattern')::text
       OR email LIKE sqlc.narg('q_pattern')::text
       OR (sqlc.narg('q_digits')::text IS NOT NULL AND phone LIKE sqlc.narg('q_digits')::text))
  AND (
    NOT @after_set::bool
    OR (NOT @after_name_null::bool AND (
         name IS NULL
         OR lower(name) COLLATE "C" > @after_key::text
         OR (lower(name) COLLATE "C" = @after_key::text AND id > @after_id::uuid)))
    OR (@after_name_null::bool AND name IS NULL AND id > @after_id::uuid)
  )
ORDER BY (name IS NULL), (lower(name) COLLATE "C"), id
LIMIT @row_limit;

-- name: ListContactsByCreated :many
SELECT * FROM contacts
WHERE tenant_id = @tenant_id
  AND (deleted_at IS NOT NULL) = @deleted::bool
  AND merged_into_id IS NULL -- spec 0037: a merged contact is reached through the one it joined
  AND (sqlc.narg('blocked')::bool IS NULL OR (blocked_at IS NOT NULL) = sqlc.narg('blocked')::bool)
  AND (sqlc.narg('q_pattern')::text IS NULL
       OR lower(name) LIKE sqlc.narg('q_pattern')::text
       OR email LIKE sqlc.narg('q_pattern')::text
       OR (sqlc.narg('q_digits')::text IS NOT NULL AND phone LIKE sqlc.narg('q_digits')::text))
  AND (NOT @after_set::bool OR (created_at, id) < (@after_created_at::timestamptz, @after_id::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: SetContactAttributes :one
-- Spec 0038 §6: only the keys sent change, under the row lock; the version does not move.
UPDATE contacts
SET custom_attributes = (custom_attributes || @set::jsonb) - @unset::text[], updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ReplaceContactAttributes :exec
-- Merging and undoing a merge write the whole set (spec 0038 §5.9).
UPDATE contacts SET custom_attributes = @attrs::jsonb WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountContactAttribute :one
SELECT count(*) FROM contacts
WHERE tenant_id = @tenant_id AND custom_attributes @? (@path::text)::jsonpath;

-- name: CountContactAttributeOptions :one
SELECT count(*) FROM contacts
WHERE tenant_id = @tenant_id AND custom_attributes ->> @key::text = ANY (@options::text[]);

-- name: PurgeContactAttribute :execrows
-- Removes a deleted attribute from a batch of contacts (spec 0038 §5.5).
UPDATE contacts AS t SET custom_attributes = t.custom_attributes - @key::text
WHERE t.tenant_id = @tenant_id AND t.id IN (
    SELECT b.id FROM contacts AS b
    WHERE b.tenant_id = @tenant_id AND b.custom_attributes @? (@path::text)::jsonpath
    ORDER BY b.id
    LIMIT @lim
    -- No SKIP LOCKED: a row another transaction holds would be left with the value for good.
    FOR UPDATE
);
