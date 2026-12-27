-- Spec 0060: pipelines and their stages. Every query filters by tenant_id even though RLS
-- filters too.

-- name: InsertPipeline :one
INSERT INTO pipelines (id, tenant_id, name, currency, is_default, position, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @currency, @is_default, @position, @now, @now)
RETURNING *;

-- name: InsertDefaultPipeline :one
-- The pipeline of the first visit. No row: another request created it first.
INSERT INTO pipelines (id, tenant_id, name, currency, is_default, position, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @currency, true, 0, @now, @now)
ON CONFLICT (tenant_id) WHERE is_default AND archived_at IS NULL DO NOTHING
RETURNING *;

-- name: CountPipelines :one
SELECT count(*) FROM pipelines WHERE tenant_id = @tenant_id;

-- name: ListPipelines :many
SELECT * FROM pipelines
WHERE tenant_id = @tenant_id AND (@with_archived::bool OR archived_at IS NULL)
ORDER BY archived_at IS NOT NULL, is_default DESC, position, created_at;

-- name: GetPipeline :one
SELECT * FROM pipelines WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockPipeline :one
SELECT * FROM pipelines WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: UpdatePipeline :one
-- No row: the version moved.
UPDATE pipelines
SET name = @name, currency = @currency, archived_at = sqlc.narg(archived_at),
    is_default = is_default AND sqlc.narg(archived_at)::timestamptz IS NULL,
    version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: TouchPipeline :one
-- A change of its stages is a change of the pipeline: its version moves.
UPDATE pipelines SET version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: ListStages :many
SELECT * FROM pipeline_stages
WHERE tenant_id = @tenant_id AND pipeline_id = ANY(@pipeline_ids::uuid[]) AND archived_at IS NULL
ORDER BY pipeline_id, position;

-- name: GetStage :one
SELECT * FROM pipeline_stages WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockStage :one
-- Moves into a column take turns: the order of its cards is computed under this lock.
SELECT * FROM pipeline_stages WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: InsertStage :exec
INSERT INTO pipeline_stages (id, tenant_id, pipeline_id, name, kind, probability, position, created_at, updated_at)
VALUES (@id, @tenant_id, @pipeline_id, @name, @kind, @probability, @position, @now, @now);

-- name: UpdateStage :execrows
UPDATE pipeline_stages
SET name = @name, kind = @kind, probability = @probability, position = @position, updated_at = @now
WHERE tenant_id = @tenant_id AND pipeline_id = @pipeline_id AND id = @id AND archived_at IS NULL;

-- name: ArchiveStage :exec
UPDATE pipeline_stages SET archived_at = @now, position = -1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DealsInStage :one
-- Deals of any state still in the stage: it cannot be archived while it has them.
SELECT count(*) FROM deals WHERE tenant_id = @tenant_id AND stage_id = @stage_id;
