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
SELECT user_id, created_at, auto_assign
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

-- name: SetMemberAutoAssign :execrows
-- Spec 0027. 0 rows: the person is not a member of the inbox.
UPDATE inbox_members SET auto_assign = @auto_assign
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND user_id = @user_id;

-- name: AutoAssignMemberIDs :many
-- Spec 0027: the members who receive conversations automatically.
SELECT user_id FROM inbox_members
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND auto_assign
ORDER BY user_id;

-- name: AutoAssignInboxesOfUser :many
-- Spec 0027: the inboxes that assign automatically to the person (to drain their queues
-- when the person comes online or has room again).
SELECT m.inbox_id FROM inbox_members m
JOIN inboxes i ON i.tenant_id = m.tenant_id AND i.id = m.inbox_id
WHERE m.tenant_id = @tenant_id AND m.user_id = @user_id AND m.auto_assign AND i.auto_assign AND i.archived_at IS NULL
ORDER BY m.inbox_id;
