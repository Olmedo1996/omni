-- An invitation is open while neither accepted nor revoked; open and past expires_at it
-- is expired (it can be resent, not accepted).

-- name: InsertInvitation :execrows
-- 0 rows: there is already an open invitation for that email (invitation_pending). DO
-- NOTHING instead of a unique violation, so the transaction stays usable.
INSERT INTO invitations (id, tenant_id, email, role, invited_by, expires_at, created_at)
VALUES (@id, @tenant_id, @email, @role, @invited_by, @expires_at, @now::timestamptz)
ON CONFLICT (tenant_id, email) WHERE accepted_at IS NULL AND revoked_at IS NULL DO NOTHING;

-- name: RevokeExpiredOpen :exec
-- Inviting again an email whose open invitation expired revokes the old one.
UPDATE invitations
SET revoked_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND email = @email
  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at <= @now::timestamptz;

-- name: GetInvitation :one
SELECT id, tenant_id, email, role, invited_by, expires_at, last_sent_at, accepted_at, revoked_at, created_at
FROM invitations
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListOpenInvitations :many
SELECT id, tenant_id, email, role, invited_by, expires_at, last_sent_at, accepted_at, revoked_at, created_at
FROM invitations
WHERE tenant_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL
ORDER BY created_at DESC, id DESC;

-- name: GetPendingInvitationByTokenHash :one
-- Open and not expired.
SELECT id, tenant_id, email, role, invited_by, expires_at
FROM invitations
WHERE tenant_id = @tenant_id AND token_hash = @token_hash
  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > @now::timestamptz;

-- name: SetInvitationToken :execrows
-- The worker stores the hash of the link it is about to send: the previous link stops
-- working. 0 rows: the invitation is no longer open (nothing to send).
UPDATE invitations
SET token_hash = @token_hash, last_sent_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: ExtendInvitation :execrows
-- Resend: a new expiry. The token hash stays until the worker sends the new link.
UPDATE invitations
SET expires_at = @expires_at
WHERE tenant_id = @tenant_id AND id = @id AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: RevokeInvitation :execrows
-- Idempotent: a revoked invitation keeps its first revoked_at. 0 rows: accepted or absent.
UPDATE invitations
SET revoked_at = coalesce(revoked_at, @now::timestamptz)
WHERE tenant_id = @tenant_id AND id = @id AND accepted_at IS NULL;

-- name: ConsumeInvitation :one
-- One use: only one of concurrent accepts gets the row (no row: invalid_token).
UPDATE invitations
SET accepted_at = @now::timestamptz, accepted_by = @accepted_by
WHERE tenant_id = @tenant_id AND token_hash = @token_hash
  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > @now::timestamptz
RETURNING id, email, role;

-- name: SetInvitationAcceptedBy :exec
UPDATE invitations
SET accepted_by = @accepted_by
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ConsumeInvitationByEmail :one
-- A login through the company's provider (spec 0022) accepts the open invitation of
-- that email: the provider vouched for the address, like the link does. One use: only
-- one of concurrent logins gets the row.
UPDATE invitations
SET accepted_at = @now::timestamptz, accepted_by = @accepted_by
WHERE tenant_id = @tenant_id AND email = @email
  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > @now::timestamptz
RETURNING id, role;
