-- Spec 0065: possible duplicates and the contact settings. Every query filters by tenant_id
-- even though RLS filters too. A pair is stored with the lower id first.

-- name: InsertDuplicate :one
-- An open pair that exists already gains the proof if it had none. No row: the pair was
-- dismissed or merged, which keeps its state. inserted tells a new pair from a known one.
INSERT INTO contact_duplicates (tenant_id, contact_low, contact_high, reason, value, source, value_proved_by, created_at)
VALUES (@tenant_id, @contact_low, @contact_high, @reason, @value, @source, sqlc.narg('value_proved_by'), @now::timestamptz)
ON CONFLICT (tenant_id, contact_low, contact_high) DO UPDATE
SET value_proved_by = COALESCE(contact_duplicates.value_proved_by, EXCLUDED.value_proved_by)
WHERE contact_duplicates.state = 'open'
RETURNING *, (xmax = 0)::bool AS inserted;

-- name: GetDuplicateForUpdate :one
SELECT * FROM contact_duplicates WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: GetDuplicatePairForUpdate :one
SELECT * FROM contact_duplicates
WHERE tenant_id = @tenant_id AND contact_low = @contact_low AND contact_high = @contact_high
FOR UPDATE;

-- name: ListOpenDuplicates :many
-- Newest first, by (created_at, id). Pairs whose contacts are no longer active wait out of
-- the list: a restore brings them back.
SELECT d.*,
       l.name AS low_name, l.email AS low_email, l.phone AS low_phone,
       h.name AS high_name, h.email AS high_email, h.phone AS high_phone
FROM contact_duplicates d
JOIN contacts l ON l.tenant_id = d.tenant_id AND l.id = d.contact_low
JOIN contacts h ON h.tenant_id = d.tenant_id AND h.id = d.contact_high
WHERE d.tenant_id = @tenant_id AND d.state = 'open'
  AND l.deleted_at IS NULL AND h.deleted_at IS NULL
  AND (sqlc.narg('before_at')::timestamptz IS NULL
       OR (d.created_at, d.id) < (sqlc.narg('before_at')::timestamptz, sqlc.narg('before_id')::uuid))
  AND (sqlc.narg('contact_id')::uuid IS NULL OR sqlc.narg('contact_id')::uuid IN (d.contact_low, d.contact_high))
ORDER BY d.created_at DESC, d.id DESC
LIMIT @lim;

-- name: CountOpenDuplicates :one
SELECT count(*) FROM contact_duplicates d
JOIN contacts l ON l.tenant_id = d.tenant_id AND l.id = d.contact_low
JOIN contacts h ON h.tenant_id = d.tenant_id AND h.id = d.contact_high
WHERE d.tenant_id = @tenant_id AND d.state = 'open' AND l.deleted_at IS NULL AND h.deleted_at IS NULL;

-- name: DecideDuplicate :one
-- No row: it was decided already.
UPDATE contact_duplicates SET state = @state, decided_at = @now::timestamptz, decided_by = sqlc.narg('decided_by')
WHERE tenant_id = @tenant_id AND id = @id AND state = 'open'
RETURNING *;

-- name: SetPairState :exec
-- A merge or its undo decides the pair of the two contacts, whatever its state was.
UPDATE contact_duplicates SET state = @state, decided_at = @now::timestamptz, decided_by = sqlc.narg('decided_by')
WHERE tenant_id = @tenant_id AND contact_low = @contact_low AND contact_high = @contact_high;

-- name: DuplicatesOfContact :many
-- The other pairs of a merged contact, which pass to the contact that stays.
SELECT * FROM contact_duplicates
WHERE tenant_id = @tenant_id AND (contact_low = @contact_id OR contact_high = @contact_id)
  AND NOT (contact_low = LEAST(@contact_id, @kept_id)::uuid AND contact_high = GREATEST(@contact_id, @kept_id)::uuid);

-- name: DeleteDuplicate :exec
DELETE FROM contact_duplicates WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteDuplicatesOfContact :exec
-- Erasing a contact removes its pairs: they hold its phone or email.
DELETE FROM contact_duplicates WHERE tenant_id = @tenant_id AND (contact_low = @contact_id OR contact_high = @contact_id);

-- name: PurgeDecidedDuplicates :execrows
-- From the daily job, one company at a time.
DELETE FROM contact_duplicates WHERE tenant_id = @tenant_id AND state <> 'open' AND decided_at < @before::timestamptz;

-- name: GetContactSettings :one
SELECT * FROM contact_settings WHERE tenant_id = @tenant_id;

-- name: UpsertContactSettings :one
-- No row: the version moved (409 version_conflict). Version 0 creates the row.
INSERT INTO contact_settings (tenant_id, auto_merge, version, updated_by, updated_at)
VALUES (@tenant_id, @auto_merge, 1, @updated_by, @now::timestamptz)
ON CONFLICT (tenant_id) DO UPDATE
SET auto_merge = EXCLUDED.auto_merge, version = contact_settings.version + 1,
    updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at
WHERE contact_settings.version = @version
RETURNING *;

-- name: SetProvedPhone :exec
-- The phone a channel proved, if it is still the contact's (any form of it).
UPDATE contacts
SET proved_phone = phone,
    proved_by = (SELECT ARRAY(SELECT DISTINCT unnest(proved_by || ARRAY[@by::text]) ORDER BY 1))
WHERE tenant_id = @tenant_id AND id = @id AND phone IS NOT NULL
  AND phone_key = public.contact_phone_key(@phone)
  AND (proved_phone IS DISTINCT FROM phone OR NOT (@by::text = ANY (proved_by)));

-- name: SetProvedEmail :exec
UPDATE contacts
SET proved_email = email,
    proved_by = (SELECT ARRAY(SELECT DISTINCT unnest(proved_by || ARRAY[@by::text]) ORDER BY 1))
WHERE tenant_id = @tenant_id AND id = @id AND email = @email
  AND (proved_email IS DISTINCT FROM email OR NOT (@by::text = ANY (proved_by)));

-- name: CountAutoMergesSince :one
SELECT count(*) FROM contact_merges WHERE tenant_id = @tenant_id AND automatic AND created_at >= @since::timestamptz;
