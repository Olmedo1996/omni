-- Spec 0043: company API keys. Every query runs under the company of the key (RLS).

-- name: InsertKey :one
INSERT INTO api_keys (id, tenant_id, user_id, name, secret_hash, hint, read_only, expires_at, created_by, created_at)
VALUES (@id, @tenant_id, @user_id, @name, @secret_hash, @hint, @read_only, @expires_at, @created_by, @now)
RETURNING *;

-- name: ListKeys :many
SELECT * FROM api_keys
WHERE revoked_at IS NULL OR revoked_at > @since
ORDER BY created_at DESC
LIMIT 100;

-- name: CountActive :one
SELECT count(*) FROM api_keys
WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > @now);

-- name: KeyByHash :one
SELECT * FROM api_keys WHERE secret_hash = @secret_hash;

-- name: KeyByID :one
SELECT * FROM api_keys WHERE id = @id;

-- name: RevokeKey :one
UPDATE api_keys SET revoked_at = @now, revoked_by = @by
WHERE id = @id AND revoked_at IS NULL
RETURNING *;

-- name: TouchKey :exec
UPDATE api_keys SET last_used_at = @now
WHERE id = @id AND (last_used_at IS NULL OR last_used_at < @cutoff);
