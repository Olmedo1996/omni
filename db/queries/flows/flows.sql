-- Spec 0063: flows, their published versions and the runs of conversations through them.

-- name: CreateFlow :one
INSERT INTO flows (id, tenant_id, name, description, draft, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @description, @draft, @created_by, @now::timestamptz, @now::timestamptz)
RETURNING *;

-- name: GetFlow :one
SELECT * FROM flows WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockFlow :one
SELECT * FROM flows WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ListFlows :many
-- The flows of the company with the number of their published version and how many
-- conversations walk them now. Archived ones only when asked.
SELECT f.*, v.number AS published_number,
       (SELECT count(*) FROM flow_runs r WHERE r.tenant_id = f.tenant_id AND r.flow_id = f.id AND r.state = 'active')::bigint AS active_runs
FROM flows f
LEFT JOIN flow_versions v ON v.tenant_id = f.tenant_id AND v.id = f.published_version_id
WHERE f.tenant_id = @tenant_id AND (@archived::boolean OR f.archived_at IS NULL)
ORDER BY f.archived_at NULLS FIRST, lower(f.name), f.id
LIMIT 200;

-- name: UpdateFlow :one
UPDATE flows SET name = @name, description = @description, draft = @draft, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: SetArchived :one
UPDATE flows SET archived_at = sqlc.narg(archived_at)::timestamptz, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DeleteFlow :execrows
DELETE FROM flows WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountRuns :one
SELECT count(*)::bigint FROM flow_runs WHERE tenant_id = @tenant_id AND flow_id = @flow_id;

-- name: NextVersionNumber :one
SELECT (coalesce(max(number), 0) + 1)::int FROM flow_versions WHERE tenant_id = @tenant_id AND flow_id = @flow_id;

-- name: InsertVersion :one
INSERT INTO flow_versions (id, tenant_id, flow_id, number, name, graph, published_by, published_at)
VALUES (@id, @tenant_id, @flow_id, @number, @name, @graph, @published_by, @now::timestamptz)
RETURNING *;

-- name: SetPublished :one
UPDATE flows SET published_version_id = @version_id, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: GetVersion :one
SELECT * FROM flow_versions WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertRun :one
INSERT INTO flow_runs (id, tenant_id, flow_id, version_id, conversation_id, node_id, started_at)
VALUES (@id, @tenant_id, @flow_id, @version_id, @conversation_id, @node_id, @now::timestamptz)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: LockRun :one
SELECT * FROM flow_runs WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: SaveRun :one
-- Only an active run moves: one the conversation ended meanwhile stays as it is.
UPDATE flow_runs SET state = @state, node_id = @node_id, waiting = @waiting, retries = @retries,
    wait_until = sqlc.narg(wait_until)::timestamptz, read_seq = @read_seq, steps = @steps, answers = @answers,
    reason = sqlc.narg(reason)::text, ended_at = sqlc.narg(ended_at)::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND state = 'active'
RETURNING *;

-- name: EndRun :execrows
UPDATE flow_runs SET state = @state, reason = @reason, waiting = false, wait_until = NULL, ended_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND state = 'active';

-- name: Tenants :many
-- Runs without a company: tenants is a global table, while row level security hides the
-- runs of every company there. Each company then looks for its due runs on its own.
SELECT id FROM tenants ORDER BY id;

-- name: DueRuns :many
-- The runs of the company whose time came, for the sweep.
SELECT id FROM flow_runs
WHERE tenant_id = @tenant_id AND state = 'active' AND waiting AND wait_until IS NOT NULL AND wait_until <= @now::timestamptz
ORDER BY wait_until
LIMIT @lim;

-- name: PurgeRuns :execrows
-- Ended runs older than the retention (13 months), company by company.
DELETE FROM flow_runs fr WHERE fr.tenant_id = @tenant_id AND fr.id IN (
    SELECT r.id FROM flow_runs r
    WHERE r.tenant_id = @tenant_id AND r.state <> 'active' AND r.ended_at < @before::timestamptz
    LIMIT @lim
);
