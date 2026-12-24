-- Spec 0036: two-step sign-in. Global tables, read by the user id of a validated session or
-- of a checked password.

-- name: GetUserMFA :one
SELECT user_id, secret_ciphertext, secret_key_id, enabled_at, last_used_step
FROM user_mfa
WHERE user_id = @user_id;

-- name: UpsertPendingMFA :execrows
-- A new setup replaces a pending one; an enabled one is left alone (0 rows).
INSERT INTO user_mfa (user_id, secret_ciphertext, secret_key_id, enabled_at, last_used_step, created_at, updated_at)
VALUES (@user_id, @secret_ciphertext, @secret_key_id, NULL, 0, @now::timestamptz, @now::timestamptz)
ON CONFLICT (user_id) DO UPDATE
SET secret_ciphertext = EXCLUDED.secret_ciphertext, secret_key_id = EXCLUDED.secret_key_id,
    last_used_step = 0, updated_at = EXCLUDED.updated_at
WHERE user_mfa.enabled_at IS NULL;

-- name: UseMFAStep :execrows
-- Accepts a code of step only if no later or equal step was accepted: the same code twice,
-- even in two requests at once, changes 1 row then 0 (§6). enabled says which state the
-- row must be in (a pending setup is confirmed with its first code).
UPDATE user_mfa
SET last_used_step = @step, updated_at = @now::timestamptz
WHERE user_id = @user_id AND last_used_step < @step AND (enabled_at IS NOT NULL) = @enabled::boolean;

-- name: EnableMFA :execrows
UPDATE user_mfa
SET enabled_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE user_id = @user_id AND enabled_at IS NULL;

-- name: DeleteUserMFA :execrows
DELETE FROM user_mfa WHERE user_id = @user_id;

-- name: DeleteBackupCodes :exec
DELETE FROM user_mfa_backup_codes WHERE user_id = @user_id;

-- name: InsertBackupCode :exec
INSERT INTO user_mfa_backup_codes (id, user_id, code_hash, used_at, created_at)
VALUES (@id, @user_id, @code_hash, NULL, @now::timestamptz);

-- name: UseBackupCode :execrows
-- One use: of two requests with the same code, only one changes the row (§6).
UPDATE user_mfa_backup_codes
SET used_at = @now::timestamptz
WHERE user_id = @user_id AND code_hash = @code_hash AND used_at IS NULL;

-- name: CountUnusedBackupCodes :one
SELECT count(*) FROM user_mfa_backup_codes WHERE user_id = @user_id AND used_at IS NULL;

-- name: InsertMFAChallenge :exec
INSERT INTO mfa_challenges (token_hash, user_id, mode, password_fingerprint, attempts, user_agent, ip, created_at, expires_at)
VALUES (@token_hash, @user_id, @mode, @password_fingerprint, 0, @user_agent, @ip, @now::timestamptz, @expires_at);

-- name: SpendMFAChallengeAttempt :one
-- One try of the second step: counts it and returns the challenge while it has tries left
-- and has not expired. No row: unknown, expired or out of tries.
UPDATE mfa_challenges
SET attempts = attempts + 1
WHERE token_hash = @token_hash AND attempts < @max_attempts AND expires_at > @now::timestamptz
RETURNING user_id, mode, password_fingerprint, user_agent, ip;

-- name: GetMFAChallenge :one
-- Reads a challenge without spending a try (the enroll setup shows the QR first).
SELECT user_id, mode, password_fingerprint
FROM mfa_challenges
WHERE token_hash = @token_hash AND attempts < @max_attempts AND expires_at > @now::timestamptz;

-- name: DeleteMFAChallenge :execrows
-- Consumes it: of two right codes at once only one deletes the row and opens a session.
DELETE FROM mfa_challenges WHERE token_hash = @token_hash;

-- name: DeleteUserMFAChallenges :exec
DELETE FROM mfa_challenges WHERE user_id = @user_id;

-- name: DeleteExpiredMFAChallenges :execrows
DELETE FROM mfa_challenges WHERE expires_at < @now::timestamptz;

-- name: ListMFAEnabled :many
-- Which of ids have two-step sign-in on (the members list of an admin).
SELECT user_id FROM user_mfa WHERE user_id = ANY(@user_ids::uuid[]) AND enabled_at IS NOT NULL
UNION
SELECT DISTINCT user_id FROM user_passkeys WHERE user_id = ANY(@user_ids::uuid[]);

-- name: ListMFASecretsToReencrypt :many
-- Secrets sealed with another key than the current one (re-encryption, spec 0023 §4).
SELECT user_id, secret_ciphertext, secret_key_id FROM user_mfa
WHERE secret_key_id <> @current_key_id
ORDER BY user_id
LIMIT @max_rows;

-- name: ReplaceMFASecret :execrows
UPDATE user_mfa
SET secret_ciphertext = @secret_ciphertext, secret_key_id = @secret_key_id
WHERE user_id = @user_id AND secret_key_id = @old_key_id;
