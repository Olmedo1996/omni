-- Every query filters by tenant_id even though RLS filters too. Names, emails and roles
-- of the members come from identity and tenancy through their public APIs, not from joins.

-- name: AddMembers :execrows
-- Rows added; the ones that were already members are skipped. A person who is not a
-- member of the company fails with foreign_key_violation (23503) and adds nobody.
INSERT INTO inbox_members (tenant_id, inbox_id, user_id, created_at)
SELECT @tenant_id, @inbox_id, u, @now::timestamptz
FROM unnest(@user_ids::uuid[]) AS u
ON CONFLICT (inbox_id, user_id) DO NOTHING;

-- name: RemoveMember :execrows
DELETE FROM inbox_members
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND user_id = @user_id;

-- name: ListMembers :many
SELECT user_id, created_at
FROM inbox_members
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id
ORDER BY created_at, user_id;

-- name: IsMember :one
SELECT EXISTS (
    SELECT 1 FROM inbox_members
    WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND user_id = @user_id
);

-- name: MemberUserIDs :many
SELECT user_id FROM inbox_members
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id
ORDER BY user_id;
