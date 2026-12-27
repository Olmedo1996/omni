-- Spec 0059: a contact's marketing consent and its history.

-- name: SetContactConsent :one
-- No row: the contact is gone, or already has that consent. A change of consent is a change
-- of the contact, so a form open on the old version gets a conflict.
UPDATE contacts
SET marketing_consent = @status, marketing_consent_at = @now::timestamptz,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL AND marketing_consent <> @status
RETURNING *;

-- name: InsertConsentEvent :exec
INSERT INTO contact_consent_events (id, tenant_id, contact_id, status, source, actor_id, note, created_at)
VALUES (@id, @tenant_id, @contact_id, @status, @source, @actor_id, sqlc.narg(note)::text, @now::timestamptz);

-- name: ListConsentEvents :many
SELECT * FROM contact_consent_events
WHERE tenant_id = @tenant_id AND contact_id = @contact_id
ORDER BY created_at DESC, id DESC
LIMIT 50;
