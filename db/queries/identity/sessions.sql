-- name: InsertSession :exec
INSERT INTO sessions (id, token_hash, user_id, auth_method, user_agent, ip, created_at, last_seen_at)
VALUES (@id, @token_hash, @user_id, 'local', @user_agent, @ip, @now::timestamptz, @now::timestamptz);

-- name: InsertSSOSession :exec
-- Spec 0022: a session opened by a company's OIDC provider starts in that company.
INSERT INTO sessions (id, token_hash, user_id, auth_method, auth_tenant_id, auth_provider_id, active_tenant_id,
                      user_agent, ip, created_at, last_seen_at)
VALUES (@id, @token_hash, @user_id, 'oidc', @tenant_id, @provider_id, @tenant_id,
        @user_agent, @ip, @now::timestamptz, @now::timestamptz);

-- name: GetActiveSessionByTokenHash :one
-- A session is active if not revoked, used in the last idle_ttl and younger than max_ttl.
-- Spec 0036: mfa_enabled says whether the person has two-step sign-in on (the company guard):
-- the app, or since spec 0046 at least one passkey.
SELECT s.id, s.user_id, s.last_seen_at, s.active_tenant_id, s.auth_method, s.auth_tenant_id, s.created_at,
       (m.enabled_at IS NOT NULL OR EXISTS (SELECT 1 FROM user_passkeys p WHERE p.user_id = s.user_id))::boolean AS mfa_enabled
FROM sessions s
LEFT JOIN user_mfa m ON m.user_id = s.user_id
WHERE s.token_hash = @token_hash
  AND s.revoked_at IS NULL
  AND s.last_seen_at > @idle_since
  AND s.created_at > @created_since;

-- name: TouchSession :exec
-- At most one write per session and minute, whatever the number of requests.
UPDATE sessions
SET last_seen_at = @now::timestamptz
WHERE id = @id AND last_seen_at < @touch_before;

-- name: RevokeSession :execrows
UPDATE sessions
SET revoked_at = @now::timestamptz
WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: RevokeUserSessions :exec
-- Every session of the user, except keep (uuid.Nil keeps none).
UPDATE sessions
SET revoked_at = @now::timestamptz
WHERE user_id = @user_id AND revoked_at IS NULL AND id <> @keep;

-- name: ListActiveSessions :many
SELECT id, user_agent, ip, created_at, last_seen_at
FROM sessions
WHERE user_id = @user_id
  AND revoked_at IS NULL
  AND last_seen_at > @idle_since
  AND created_at > @created_since
ORDER BY last_seen_at DESC, id DESC;

-- name: DeleteExpiredSessions :execrows
-- Sessions revoked, idle or past their maximum age before @before (retention, spec §8).
DELETE FROM sessions
WHERE revoked_at < @before::timestamptz OR last_seen_at < @idle_before OR created_at < @created_before;

-- name: SetActiveTenant :execrows
-- Spec 0004: only after the tenancy module checked the membership.
UPDATE sessions
SET active_tenant_id = @tenant_id
WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: ClearActiveTenant :exec
-- The user left or was removed from the company: no session of theirs keeps it active.
UPDATE sessions
SET active_tenant_id = NULL
WHERE user_id = @user_id AND active_tenant_id = @tenant_id;
