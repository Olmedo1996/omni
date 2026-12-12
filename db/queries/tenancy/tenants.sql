-- tenants is global (no RLS): the use cases only read the active company, a company the
-- user is a member of, or the one they just created.

-- name: InsertTenant :exec
INSERT INTO tenants (id, name, default_locale, time_zone, created_by, created_at, updated_at)
VALUES (@id, @name, @default_locale, @time_zone, @created_by, @now::timestamptz, @now::timestamptz);

-- name: GetTenant :one
SELECT id, name, default_locale, time_zone, version
FROM tenants
WHERE id = $1;

-- name: LockTenant :one
-- Serializes the changes that could leave the company without an admin (spec §5).
-- NO KEY UPDATE still serializes the callers, but does not block the inserts of other tables
-- that reference the company (they take FOR KEY SHARE).
SELECT id FROM tenants WHERE id = $1 FOR NO KEY UPDATE;

-- name: UpdateTenant :one
-- Optimistic concurrency: no row when version changed since the client read it.
UPDATE tenants
SET name = @name, default_locale = @default_locale, time_zone = @time_zone,
    version = version + 1, updated_at = @now::timestamptz
WHERE id = @id AND version = @version
RETURNING id, name, default_locale, time_zone, version;

-- name: UpsertDevTenant :exec
-- DEVELOPMENT ONLY: the demo company with a fixed id (idempotent).
INSERT INTO tenants (id, name, created_by, created_at, updated_at)
VALUES (@id, @name, @created_by, @now::timestamptz, @now::timestamptz)
ON CONFLICT (id) DO NOTHING;
