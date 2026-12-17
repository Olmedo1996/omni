-- Spec 0027: availability and presence of each person (module assignments). Every query
-- filters by tenant_id even though RLS filters too.

-- name: GetAvailability :one
SELECT * FROM agent_availability WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: SetAvailability :one
-- The person chooses; a new row starts with that status.
INSERT INTO agent_availability (tenant_id, user_id, status, updated_at)
VALUES (@tenant_id, @user_id, @status, @now::timestamptz)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET status = EXCLUDED.status, updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: EnsureAvailability :exec
-- One row per person and company, created the first time it is needed (online by default).
INSERT INTO agent_availability (tenant_id, user_id, updated_at)
SELECT @tenant_id, u, @now::timestamptz FROM unnest(@user_ids::uuid[]) AS u
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- name: Heartbeat :many
-- Marks the people with an open app as seen now, in one statement per company, and returns
-- the ones that were not connected before (seen before @stale_before, or never): their
-- inboxes drain their queues.
WITH prev AS (
    SELECT user_id, last_seen_at FROM agent_availability
    WHERE tenant_id = @tenant_id AND user_id = ANY(@user_ids::uuid[])
    FOR UPDATE
)
UPDATE agent_availability a SET last_seen_at = @now::timestamptz
FROM prev
WHERE a.tenant_id = @tenant_id AND a.user_id = prev.user_id
RETURNING a.user_id, a.status, (prev.last_seen_at IS NULL OR prev.last_seen_at < @stale_before::timestamptz)::boolean AS came_online;

-- name: ListAvailability :many
SELECT * FROM agent_availability WHERE tenant_id = @tenant_id AND user_id = ANY(@user_ids::uuid[]) ORDER BY user_id;

-- name: LockAvailability :one
-- Orders the assignments to one person: two jobs that chose them count their load one after
-- the other (spec 0027 §6).
SELECT * FROM agent_availability WHERE tenant_id = @tenant_id AND user_id = @user_id FOR UPDATE;

-- name: MarkAutoAssigned :exec
UPDATE agent_availability SET last_auto_assigned_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: ListTenantIDs :many
-- The companies, for the sweep, which then works inside each one.
SELECT id FROM tenants ORDER BY id;
