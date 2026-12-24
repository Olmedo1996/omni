-- Spec 0046: remembered devices. Global tables, always filtered by user_id.

-- name: InsertTrustedDevice :exec
INSERT INTO trusted_devices (id, user_id, token_hash, label, created_at, last_used_at, expires_at)
VALUES (@id, @user_id, @token_hash, @label, @now::timestamptz, NULL, @expires_at);

-- name: LockUserForDevices :exec
-- Serializes the devices of one person, so the limit holds under simultaneous logins.
SELECT id FROM users WHERE id = @user_id FOR UPDATE;

-- name: PruneTrustedDevices :execrows
-- Keeps the newest @keep devices of the person: the oldest use goes first.
DELETE FROM trusted_devices t
WHERE t.user_id = @user_id::uuid AND t.id NOT IN (
    SELECT d.id FROM trusted_devices d
    WHERE d.user_id = @user_id::uuid
    ORDER BY coalesce(d.last_used_at, d.created_at) DESC, d.id DESC
    LIMIT @keep::int
);

-- name: GetTrustedDevice :one
SELECT id, user_id, label, created_at, last_used_at, expires_at
FROM trusted_devices
WHERE token_hash = @token_hash AND expires_at > @now::timestamptz;

-- name: TouchTrustedDevice :exec
UPDATE trusted_devices SET last_used_at = @now::timestamptz WHERE id = @id;

-- name: ListTrustedDevices :many
SELECT id, user_id, label, created_at, last_used_at, expires_at
FROM trusted_devices
WHERE user_id = @user_id AND expires_at > @now::timestamptz
ORDER BY coalesce(last_used_at, created_at) DESC, id DESC;

-- name: DeleteTrustedDevice :execrows
DELETE FROM trusted_devices WHERE user_id = @user_id AND id = @id;

-- name: DeleteTrustedDevicesExcept :execrows
-- Forgets every device of the person but @keep (the zero id: all of them).
DELETE FROM trusted_devices WHERE user_id = @user_id AND id <> @keep;

-- name: DeleteExpiredTrustedDevices :execrows
DELETE FROM trusted_devices WHERE expires_at < @now::timestamptz;
