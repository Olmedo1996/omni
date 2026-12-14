-- Every query filters by tenant_id even though RLS filters too.

-- name: FindIdentity :one
-- A plain read: the caller locks the contact it points to, not the identity.
SELECT * FROM contact_identities
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND external_id = @external_id;

-- name: InsertIdentity :one
-- No row (pgx.ErrNoRows): another transaction created the same identity first and the
-- caller uses the contact of the winner.
INSERT INTO contact_identities (id, tenant_id, contact_id, connection_id, external_id, created_at)
VALUES (@id, @tenant_id, @contact_id, @connection_id, @external_id, @now::timestamptz)
ON CONFLICT (tenant_id, connection_id, external_id) DO NOTHING
RETURNING *;

-- name: ListIdentitiesByContact :many
SELECT * FROM contact_identities
WHERE tenant_id = @tenant_id AND contact_id = @contact_id
ORDER BY created_at, id;

-- name: DeleteIdentitiesByContact :exec
-- Only erasing a contact deletes identities (spec 0007 §5.5).
DELETE FROM contact_identities WHERE tenant_id = @tenant_id AND contact_id = @contact_id;

-- name: TouchIdentityInbound :exec
-- The contact wrote at @at (the provider's time). Monotonic: a message that arrives late
-- never moves the window back (spec 0020 §5.2).
UPDATE contact_identities
SET last_inbound_at = GREATEST(COALESCE(last_inbound_at, @at::timestamptz), @at::timestamptz)
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND external_id = @external_id;

-- name: ReplyIdentity :one
-- The identity to answer a contact on a connection: the one the contact wrote from last.
SELECT * FROM contact_identities
WHERE tenant_id = @tenant_id AND contact_id = @contact_id AND connection_id = @connection_id
ORDER BY last_inbound_at DESC NULLS LAST, created_at DESC, id
LIMIT 1;
