-- Spec 0054: what the AI read from a file.

-- name: QueueReading :one
-- A reading to do: a new row, or a failed or skipped one a person asks again. A row that is
-- done, running or pending stays as it is and no row comes back: nothing to queue.
INSERT INTO ai_readings (id, tenant_id, attachment_id, conversation_id, kind, status, requested_by, created_at, updated_at)
VALUES (@id, @tenant_id, @attachment_id, @conversation_id, @kind, 'pending', sqlc.narg(requested_by), @now, @now)
ON CONFLICT (tenant_id, attachment_id, kind) DO UPDATE
    SET status = 'pending', reason = NULL, requested_by = EXCLUDED.requested_by, updated_at = EXCLUDED.updated_at
    WHERE ai_readings.status IN ('failed', 'skipped') AND EXCLUDED.requested_by IS NOT NULL
RETURNING id;

-- name: GetReading :one
SELECT id, attachment_id, conversation_id, kind, status, reason, text, language, seconds, model_id, attempt,
       requested_by, created_at, updated_at
FROM ai_readings WHERE tenant_id = @tenant_id AND attachment_id = @attachment_id AND kind = @kind;

-- name: ClaimReading :one
-- Takes a pending reading for one attempt; nothing when another worker has it or it is done.
-- A reading left running since before @stale belongs to a worker that stopped: it is taken again.
UPDATE ai_readings SET status = 'running', attempt = attempt + 1, updated_at = @now
WHERE id = (SELECT r.id FROM ai_readings r WHERE r.tenant_id = @tenant_id AND r.id = @id
            AND (r.status = 'pending' OR (r.status = 'running' AND r.updated_at < @stale)) FOR UPDATE SKIP LOCKED)
RETURNING id, attachment_id, conversation_id, kind, status, reason, text, language, seconds, model_id, attempt,
          requested_by, created_at, updated_at;

-- name: FinishReading :execrows
-- Keeps the result of an attempt, only if it is still the running one.
UPDATE ai_readings SET status = @status, reason = sqlc.narg(reason), text = @text, language = @language,
    seconds = @seconds, model_id = sqlc.narg(model_id), updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND status = 'running' AND attempt = @attempt;

-- name: RetryReading :execrows
-- Gives a running reading back to the queue after an attempt that may be tried again.
UPDATE ai_readings SET status = 'pending', updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND status = 'running' AND attempt = @attempt;

-- name: ListConversationReadings :many
SELECT id, attachment_id, conversation_id, kind, status, reason, text, language, seconds, model_id, attempt,
       requested_by, created_at, updated_at
FROM ai_readings WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id
ORDER BY created_at, id;

-- name: ReviewReadings :many
-- A batch of the history review (spec 0066 §4.6): the next readings with text after a cursor.
SELECT id, text FROM ai_readings
WHERE tenant_id = @tenant_id AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @max_rows
FOR UPDATE;

-- name: SetReviewedReading :exec
UPDATE ai_readings SET text = @text WHERE tenant_id = @tenant_id AND id = @id;
