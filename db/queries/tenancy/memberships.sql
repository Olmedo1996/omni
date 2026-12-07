-- Every query filters by tenant_id or user_id even though RLS filters too.

-- name: InsertMembership :execrows
-- 0 rows: the user was already a member, and keeps the existing role.
INSERT INTO memberships (tenant_id, user_id, role, created_at, updated_at, last_used_at)
VALUES (@tenant_id, @user_id, @role, @now::timestamptz, @now::timestamptz, @last_used_at)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- name: GetMembership :one
SELECT tenant_id, user_id, role, created_at, last_used_at
FROM memberships
WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: ListMembers :many
SELECT user_id, role, created_at
FROM memberships
WHERE tenant_id = $1
ORDER BY created_at, user_id;

-- name: UpdateRole :execrows
UPDATE memberships
SET role = @role, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND user_id = @user_id;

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
SELECT t.id, t.name, m.role, m.last_used_at
FROM memberships m
JOIN tenants t ON t.id = m.tenant_id
WHERE m.user_id = @user_id
ORDER BY m.last_used_at DESC NULLS LAST, t.name, t.id;

-- name: GetMyMembership :one
-- Inside tx.ForUser: the tenant id from the browser only filters the user's own rows.
SELECT t.id, t.name, m.role
FROM memberships m
JOIN tenants t ON t.id = m.tenant_id
WHERE m.user_id = @user_id AND m.tenant_id = @tenant_id;
