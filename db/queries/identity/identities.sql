-- name: InsertLocalIdentity :exec
-- For 'local' the subject is the user id. Concurrent inserts for one user: the partial
-- unique index keeps one; DO NOTHING makes the loser a no-op.
INSERT INTO auth_identities (id, user_id, provider, subject, password_hash, password_changed_at, created_at, updated_at)
VALUES (@id, @user_id, 'local', @subject, @password_hash, @now::timestamptz, @now::timestamptz, @now::timestamptz)
ON CONFLICT DO NOTHING;

-- name: GetLocalIdentityByUserID :one
SELECT user_id, password_hash, password_changed_at
FROM auth_identities
WHERE user_id = $1 AND provider = 'local';

-- name: LockLocalIdentity :one
-- Login: waits for a password change or reset in progress (it holds the row lock) and
-- returns the committed hash, so a session is never created with a password that a
-- concurrent reset replaced (every new hash has a new salt: a change always shows).
SELECT password_hash
FROM auth_identities
WHERE user_id = $1 AND provider = 'local'
FOR SHARE;

-- name: UpdatePasswordHash :execrows
-- Reset: sets the new hash unconditionally.
UPDATE auth_identities
SET password_hash = @password_hash, password_changed_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE user_id = @user_id AND provider = 'local';

-- name: ChangePasswordHash :execrows
-- Change password: only if the hash is still the one checked (0 rows: a reset won).
UPDATE auth_identities
SET password_hash = @password_hash, password_changed_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE user_id = @user_id AND provider = 'local' AND password_hash = @old_hash;

-- name: RehashPassword :execrows
-- New Argon2id parameters for the same password: password_changed_at does not change,
-- and nothing happens if the hash changed since it was read.
UPDATE auth_identities
SET password_hash = @password_hash, updated_at = @now::timestamptz
WHERE user_id = @user_id AND provider = 'local' AND password_hash = @old_hash;

-- name: GetOIDCIdentityUser :one
-- Spec 0022: the user a provider's subject belongs to.
SELECT user_id
FROM auth_identities
WHERE provider = 'oidc' AND sso_provider_id = @provider_id AND subject = @subject;

-- name: InsertOIDCIdentity :execrows
-- Concurrent first logins of one person: the unique indexes keep one row and the loser
-- inserts nothing (0 rows), then reads the winner's.
INSERT INTO auth_identities (id, user_id, provider, subject, sso_provider_id, created_at, updated_at)
VALUES (@id, @user_id, 'oidc', @subject, @provider_id, @now::timestamptz, @now::timestamptz)
ON CONFLICT DO NOTHING;

-- name: GetUserOIDCSubject :one
-- The subject of a user's identity at one provider, if linked.
SELECT subject
FROM auth_identities
WHERE provider = 'oidc' AND user_id = @user_id AND sso_provider_id = @provider_id;

-- name: CountOIDCIdentitiesByProvider :one
SELECT count(*)
FROM auth_identities
WHERE provider = 'oidc' AND sso_provider_id = @provider_id;

-- name: ListUserOIDCProviders :many
-- The providers a user is linked to (their profile shows them).
SELECT sso_provider_id::uuid AS provider_id, created_at
FROM auth_identities
WHERE provider = 'oidc' AND user_id = @user_id
ORDER BY created_at;

-- name: HasLocalIdentity :one
SELECT EXISTS (SELECT 1 FROM auth_identities WHERE provider = 'local' AND user_id = @user_id);

-- name: DeleteLocalIdentity :exec
-- SSO claim of an unconfirmed account (spec 0022 §5.3): whoever registered it first
-- loses the password they chose.
DELETE FROM auth_identities WHERE user_id = $1 AND provider = 'local';
