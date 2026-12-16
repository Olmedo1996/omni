-- Every query filters by tenant_id even though RLS filters too. Names, emails and roles of
-- the members come from identity and tenancy through their public APIs, not from joins.

-- name: InsertTeam :one
INSERT INTO teams (id, tenant_id, name, description, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @description, @now, @now)
RETURNING *;

-- name: GetTeam :one
SELECT t.*, (SELECT count(*) FROM team_members m WHERE m.tenant_id = t.tenant_id AND m.team_id = t.id)::bigint AS member_count
FROM teams t
WHERE t.tenant_id = @tenant_id AND t.id = @id;

-- name: GetTeamForShare :one
-- Taken by adding members: a concurrent delete (which locks the row for update) waits for
-- us, or we wait for it and then find nothing.
SELECT * FROM teams WHERE tenant_id = @tenant_id AND id = @id FOR SHARE;

-- name: ListTeams :many
-- Every team of the company, by name, with how many members it has and whether @user_id is
-- one of them.
SELECT t.*,
  (SELECT count(*) FROM team_members m WHERE m.tenant_id = t.tenant_id AND m.team_id = t.id)::bigint AS member_count,
  EXISTS (SELECT 1 FROM team_members m WHERE m.tenant_id = t.tenant_id AND m.team_id = t.id AND m.user_id = @user_id::uuid) AS is_member
FROM teams t
WHERE t.tenant_id = @tenant_id
ORDER BY lower(t.name), t.id;

-- name: UpdateTeam :one
-- A field left NULL keeps its value, so two people changing different fields at the same
-- time lose nothing.
UPDATE teams SET name = coalesce(sqlc.narg(name), name),
  description = coalesce(sqlc.narg(description), description),
  auto_assign = coalesce(sqlc.narg(auto_assign), auto_assign), updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DeleteTeam :execrows
DELETE FROM teams WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountTeams :one
SELECT count(*) FROM teams WHERE tenant_id = @tenant_id;

-- name: AddTeamMembers :execrows
-- Rows added; the ones that were already members are skipped. A person who is not a member
-- of the company fails with foreign_key_violation (23503) and adds nobody.
INSERT INTO team_members (tenant_id, team_id, user_id, created_at)
SELECT @tenant_id, @team_id, u, @now::timestamptz
FROM unnest(@user_ids::uuid[]) AS u
ON CONFLICT (team_id, user_id) DO NOTHING;

-- name: RemoveTeamMember :execrows
DELETE FROM team_members
WHERE tenant_id = @tenant_id AND team_id = @team_id AND user_id = @user_id;

-- name: ListTeamMembers :many
SELECT user_id, created_at
FROM team_members
WHERE tenant_id = @tenant_id AND team_id = @team_id
ORDER BY created_at, user_id;

-- name: IsTeamMember :one
SELECT EXISTS (
    SELECT 1 FROM team_members
    WHERE tenant_id = @tenant_id AND team_id = @team_id AND user_id = @user_id
);

-- name: TeamIDsOfUser :many
SELECT team_id FROM team_members
WHERE tenant_id = @tenant_id AND user_id = @user_id
ORDER BY team_id;

-- name: TeamExists :one
SELECT EXISTS (SELECT 1 FROM teams WHERE tenant_id = @tenant_id AND id = @id);

-- name: TeamAutoAssign :one
-- Spec 0027: whether the team shares its conversations out automatically, and its members.
SELECT t.auto_assign,
  coalesce((SELECT array_agg(m.user_id ORDER BY m.user_id) FROM team_members m
            WHERE m.tenant_id = t.tenant_id AND m.team_id = t.id), '{}')::uuid[] AS member_ids
FROM teams t
WHERE t.tenant_id = @tenant_id AND t.id = @id;
