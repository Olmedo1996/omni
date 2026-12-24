-- Spec 0046: passkeys and WebAuthn ceremonies. Global tables, always filtered by the user
-- of the session or the challenge, or by the credential id the browser sent.

-- name: InsertPasskey :exec
INSERT INTO user_passkeys (id, user_id, credential_id, record, sign_count, aaguid, backup_eligible, backup_state, name, created_at)
VALUES (@id, @user_id, @credential_id, @record, @sign_count, sqlc.narg(aaguid)::uuid, @backup_eligible, @backup_state, @name, @now::timestamptz);

-- name: ListPasskeys :many
SELECT id, user_id, credential_id, record, sign_count, aaguid, backup_eligible, backup_state, name, created_at, last_used_at
FROM user_passkeys
WHERE user_id = @user_id
ORDER BY created_at, id;

-- name: GetPasskeyByCredential :one
SELECT id, user_id, credential_id, record, sign_count, aaguid, backup_eligible, backup_state, name, created_at, last_used_at
FROM user_passkeys
WHERE credential_id = @credential_id;

-- name: CountPasskeys :one
SELECT count(*)::int FROM user_passkeys WHERE user_id = @user_id;

-- name: UsePasskey :execrows
-- Conditional on the counter read before the check: of two sign-ins with the same
-- signature only one passes (spec 0046 §6).
UPDATE user_passkeys
SET sign_count = @new_count, backup_state = @backup_state, last_used_at = @now::timestamptz
WHERE id = @id AND sign_count = @old_count;

-- name: RenamePasskey :one
UPDATE user_passkeys SET name = @name
WHERE id = @id AND user_id = @user_id
RETURNING id, user_id, credential_id, record, sign_count, aaguid, backup_eligible, backup_state, name, created_at, last_used_at;

-- name: DeletePasskey :execrows
DELETE FROM user_passkeys WHERE id = @id AND user_id = @user_id;

-- name: DeleteUserPasskeys :execrows
DELETE FROM user_passkeys WHERE user_id = @user_id;

-- name: InsertWebAuthnChallenge :exec
INSERT INTO webauthn_challenges (id, token_hash, user_id, purpose, session, created_at, expires_at)
VALUES (@id, @token_hash, sqlc.narg(user_id)::uuid, @purpose, @session, @now::timestamptz, @expires_at);

-- name: TakeWebAuthnChallenge :one
-- Single use: consumed whether or not the answer is then right.
DELETE FROM webauthn_challenges
WHERE token_hash = @token_hash AND purpose = @purpose AND expires_at > @now::timestamptz
RETURNING user_id, session;

-- name: DeleteExpiredWebAuthnChallenges :execrows
DELETE FROM webauthn_challenges WHERE expires_at <= @now::timestamptz;
