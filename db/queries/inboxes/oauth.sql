-- Spec 0044: sign-in attempts of mailboxes connected with OAuth. Every query filters by
-- tenant_id even though RLS filters too.

-- name: InsertOAuthAttempt :exec
INSERT INTO email_oauth_attempts (state_hash, tenant_id, user_id, provider, inbox_id, verifier, expires_at, created_at)
VALUES (@state_hash, @tenant_id, @user_id, @provider, sqlc.narg('inbox_id'), @verifier, @expires_at, @created_at);

-- name: TakeOAuthAttempt :one
-- The attempt of a state, removed: a second callback with the same state finds nothing.
DELETE FROM email_oauth_attempts
WHERE tenant_id = @tenant_id AND state_hash = @state_hash
RETURNING user_id, provider, inbox_id, verifier, expires_at;

-- name: PurgeOAuthAttempts :execrows
DELETE FROM email_oauth_attempts WHERE tenant_id = @tenant_id AND expires_at < @now;

-- name: ListTenantIDs :many
-- Global: the companies the cleanup job visits.
SELECT id FROM tenants ORDER BY id;
