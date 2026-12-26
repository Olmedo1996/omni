-- Spec 0056: custom roles. Every query filters by tenant_id even though RLS filters too.

-- name: InsertCustomRole :one
INSERT INTO custom_roles (id, tenant_id, name, description, conversation_scope, permissions, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @description, @conversation_scope, @permissions::text[], @now::timestamptz, @now::timestamptz)
RETURNING *;

-- name: ListCustomRoles :many
-- With how many members have each one.
SELECT r.*, (SELECT count(*) FROM memberships m WHERE m.tenant_id = r.tenant_id AND m.custom_role_id = r.id)::int AS members
FROM custom_roles r
WHERE r.tenant_id = @tenant_id
ORDER BY lower(r.name), r.id;

-- name: GetCustomRole :one
SELECT r.*, (SELECT count(*) FROM memberships m WHERE m.tenant_id = r.tenant_id AND m.custom_role_id = r.id)::int AS members
FROM custom_roles r
WHERE r.tenant_id = @tenant_id AND r.id = @id;

-- name: LockCustomRole :one
SELECT * FROM custom_roles WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: CountCustomRoles :one
SELECT count(*) FROM custom_roles WHERE tenant_id = @tenant_id;

-- name: UpdateCustomRole :one
-- Only at the version the person read; no row means it changed (version_conflict).
UPDATE custom_roles
SET name = @name, description = @description, conversation_scope = @conversation_scope,
    permissions = @permissions::text[], version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteCustomRole :execrows
DELETE FROM custom_roles WHERE tenant_id = @tenant_id AND id = @id;
