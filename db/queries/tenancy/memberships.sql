-- Every query filters by tenant_id or user_id even though RLS filters too.

-- name: InsertMembership :execrows
-- 0 rows: the user was already a member, and keeps the existing role.
INSERT INTO memberships (tenant_id, user_id, role, created_at, updated_at, last_used_at)
VALUES (@tenant_id, @user_id, @role, @now::timestamptz, @now::timestamptz, @last_used_at)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- name: GetMembership :one
-- With the member's custom role (spec 0056), if any.
SELECT m.tenant_id, m.user_id, m.role, m.created_at, m.last_used_at, m.custom_role_id,
       r.name AS custom_role_name, r.conversation_scope AS custom_role_scope, r.permissions AS custom_role_permissions
FROM memberships m
LEFT JOIN custom_roles r ON r.tenant_id = m.tenant_id AND r.id = m.custom_role_id
WHERE m.tenant_id = @tenant_id AND m.user_id = @user_id;

-- name: ListMembers :many
SELECT m.user_id, m.role, m.created_at, m.custom_role_id,
       r.name AS custom_role_name, r.conversation_scope AS custom_role_scope, r.permissions AS custom_role_permissions
FROM memberships m
LEFT JOIN custom_roles r ON r.tenant_id = m.tenant_id AND r.id = m.custom_role_id
WHERE m.tenant_id = $1
ORDER BY m.created_at, m.user_id;

-- name: UpdateRole :execrows
-- A fixed role; it takes away the custom role, if any.
UPDATE memberships
SET role = @role, custom_role_id = NULL, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: SetCustomRole :execrows
-- A custom role (spec 0056): the member keeps role 'agent' underneath.
UPDATE memberships
SET role = 'agent', custom_role_id = @custom_role_id, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: MoveRoleMembers :execrows
-- The members of a custom role about to be deleted go to another role (spec 0056 §4).
UPDATE memberships
SET role = @role, custom_role_id = sqlc.narg(to_custom_role_id), updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND custom_role_id = @custom_role_id;

-- name: DeleteMembership :execrows
DELETE FROM memberships
WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: CountAdmins :one
SELECT count(*) FROM memberships
WHERE tenant_id = $1 AND role = 'admin';

-- name: TouchLastUsed :exec
UPDATE memberships
SET last_used_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: ListMyMemberships :many
-- Inside tx.ForUser: the memberships_read_own policy lets the user see their own rows of
-- every company; the WHERE says the same thing explicitly.
SELECT t.id, t.name, m.role, m.last_used_at, m.custom_role_id,
       r.name AS custom_role_name, r.conversation_scope AS custom_role_scope, r.permissions AS custom_role_permissions
FROM memberships m
JOIN tenants t ON t.id = m.tenant_id
LEFT JOIN custom_roles r ON r.tenant_id = m.tenant_id AND r.id = m.custom_role_id
WHERE m.user_id = @user_id
ORDER BY m.last_used_at DESC NULLS LAST, t.name, t.id;

-- name: GetMyMembership :one
-- Inside tx.ForUser: the tenant id from the browser only filters the user's own rows.
SELECT t.id, t.name, m.role, m.custom_role_id,
       r.name AS custom_role_name, r.conversation_scope AS custom_role_scope, r.permissions AS custom_role_permissions
FROM memberships m
JOIN tenants t ON t.id = m.tenant_id
LEFT JOIN custom_roles r ON r.tenant_id = m.tenant_id AND r.id = m.custom_role_id
WHERE m.user_id = @user_id AND m.tenant_id = @tenant_id;
