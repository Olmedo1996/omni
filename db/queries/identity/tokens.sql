-- name: InvalidateUnusedTokens :exec
-- Only the latest link of a purpose works: the previous unused ones are spent.
UPDATE auth_tokens
SET used_at = @now::timestamptz
WHERE user_id = @user_id AND purpose = @purpose AND used_at IS NULL;

-- name: InsertToken :exec
INSERT INTO auth_tokens (id, user_id, purpose, token_hash, expires_at, created_at)
VALUES (@id, @user_id, @purpose, @token_hash, @expires_at, @now::timestamptz);

-- name: ConsumeToken :one
-- One statement: of two concurrent uses only one gets the row.
UPDATE auth_tokens
SET used_at = @now::timestamptz
WHERE token_hash = @token_hash AND purpose = @purpose AND used_at IS NULL AND expires_at > @now::timestamptz
RETURNING user_id;

-- name: DeleteOldTokens :execrows
DELETE FROM auth_tokens
WHERE expires_at < @before::timestamptz OR used_at < @before::timestamptz;
