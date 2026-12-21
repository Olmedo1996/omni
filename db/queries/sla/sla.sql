-- Spec 0034: SLA policies, their application to conversations and the check job.

-- name: ListPolicies :many
SELECT * FROM sla_policies WHERE @archived::boolean OR archived_at IS NULL ORDER BY lower(name), id;

-- name: GetPolicy :one
SELECT * FROM sla_policies WHERE id = @id;

-- name: InsertPolicy :one
INSERT INTO sla_policies (id, tenant_id, name, description, first_response_seconds, next_response_seconds,
    resolution_seconds, business_hours, created_by)
VALUES (@id, @tenant_id, @name, @description, sqlc.narg(first_response_seconds)::integer,
    sqlc.narg(next_response_seconds)::integer, sqlc.narg(resolution_seconds)::integer, @business_hours, sqlc.narg(created_by))
RETURNING *;

-- name: UpdatePolicy :one
UPDATE sla_policies
   SET name = @name, description = @description,
       first_response_seconds = sqlc.narg(first_response_seconds)::integer,
       next_response_seconds = sqlc.narg(next_response_seconds)::integer,
       resolution_seconds = sqlc.narg(resolution_seconds)::integer,
       business_hours = @business_hours, version = version + 1, updated_at = now()
 WHERE id = @id AND version = @version
RETURNING *;

-- name: SetPolicyArchived :one
UPDATE sla_policies SET archived_at = sqlc.narg(archived_at), version = version + 1, updated_at = now()
 WHERE id = @id
RETURNING *;

-- name: ConversationState :one
-- What applying needs of a conversation, under its row lock.
SELECT id, inbox_id, team_id, assignee_id, status, cycle_started_at, cycle_replied_at, awaiting_reply_since
  FROM conversations WHERE id = @id FOR UPDATE;

-- name: ActiveSLA :one
SELECT * FROM conversation_slas WHERE conversation_id = @conversation_id AND ended_at IS NULL FOR UPDATE;

-- name: EndSLA :exec
UPDATE conversation_slas SET ended_at = @ended_at, end_reason = @end_reason, dirty = true
 WHERE id = @id AND ended_at IS NULL;

-- name: CloseWaits :exec
-- A cycle that ends closes its open wait and pause.
UPDATE sla_waits SET ended_at = @at WHERE conversation_sla_id = @id AND ended_at IS NULL;

-- name: ClosePauses :exec
UPDATE sla_pauses SET ended_at = @at WHERE conversation_sla_id = @id AND ended_at IS NULL;

-- name: InsertSLA :exec
INSERT INTO conversation_slas (id, tenant_id, conversation_id, policy_id, policy_name, first_response_seconds,
    next_response_seconds, resolution_seconds, business_hours, inbox_id, started_at, applied_by_type, applied_by_id)
VALUES (@id, @tenant_id, @conversation_id, @policy_id, @policy_name, sqlc.narg(first_response_seconds)::integer,
    sqlc.narg(next_response_seconds)::integer, sqlc.narg(resolution_seconds)::integer, @business_hours, @inbox_id,
    @started_at, @applied_by_type, sqlc.narg(applied_by_id));

-- name: InsertWait :exec
INSERT INTO sla_waits (tenant_id, conversation_sla_id, started_at) VALUES (@tenant_id, @conversation_sla_id, @started_at)
ON CONFLICT DO NOTHING;

-- name: InsertPause :exec
INSERT INTO sla_pauses (tenant_id, conversation_sla_id, started_at) VALUES (@tenant_id, @conversation_sla_id, @started_at)
ON CONFLICT DO NOTHING;

-- name: Companies :many
-- Runs without a company: tenants is a global table, while row level security hides every
-- company's SLAs there. Each company is then checked in its own transaction.
SELECT id FROM tenants ORDER BY id;

-- name: TakeToCheck :many
-- The cycles that changed or whose nearest deadline came, taken so that two jobs at once
-- take different ones (§6).
SELECT * FROM conversation_slas
 WHERE dirty OR next_check_at <= @now
 ORDER BY next_check_at NULLS FIRST, id
 LIMIT @batch
   FOR UPDATE SKIP LOCKED;

-- name: GetSLA :one
SELECT * FROM conversation_slas WHERE id = @id FOR UPDATE;

-- name: WaitsOf :many
SELECT conversation_sla_id, started_at, ended_at FROM sla_waits WHERE conversation_sla_id = ANY(@ids::uuid[]);

-- name: PausesOf :many
SELECT conversation_sla_id, started_at, ended_at FROM sla_pauses WHERE conversation_sla_id = ANY(@ids::uuid[]);

-- name: StatesOf :many
SELECT id, inbox_id, team_id, assignee_id, cycle_replied_at FROM conversations WHERE id = ANY(@ids::uuid[]);

-- name: SaveEvaluation :exec
UPDATE conversation_slas
   SET first_response_due_at = sqlc.narg(first_response_due_at), first_response_status = sqlc.narg(first_response_status),
       next_response_due_at = sqlc.narg(next_response_due_at), next_response_status = sqlc.narg(next_response_status),
       resolution_due_at = sqlc.narg(resolution_due_at), resolution_status = sqlc.narg(resolution_status),
       outcome = sqlc.narg(outcome), next_check_at = sqlc.narg(next_check_at), dirty = false, evaluated_at = @now
 WHERE id = @id;

-- name: InsertMiss :one
-- Once per cycle, kind and wait: a repeated evaluation inserts nothing and returns no row.
INSERT INTO sla_misses (tenant_id, conversation_sla_id, kind, wait_started_at, conversation_id, policy_id, inbox_id,
    team_id, assignee_id, due_at, missed_at)
VALUES (@tenant_id, @conversation_sla_id, @kind, @wait_started_at, @conversation_id, @policy_id, @inbox_id,
    sqlc.narg(team_id), sqlc.narg(assignee_id), @due_at, @missed_at)
ON CONFLICT DO NOTHING
RETURNING kind;

-- name: CurrentOf :many
-- The SLA each conversation shows: its running cycle.
SELECT * FROM conversation_slas WHERE conversation_id = ANY(@ids::uuid[]) AND ended_at IS NULL;

-- name: ReportTotals :one
-- Spec 0034 §9: cycles started in the range, those that ended resolved, and those missed. A
-- cycle still running counts in neither hit nor missed (§5.8).
SELECT count(*)::bigint AS cycles,
       count(DISTINCT s.conversation_id)::bigint AS conversations,
       count(*) FILTER (WHERE s.outcome = 'hit')::bigint AS hit,
       count(*) FILTER (WHERE s.outcome = 'missed')::bigint AS missed
  FROM conversation_slas s
  JOIN conversations c ON c.tenant_id = s.tenant_id AND c.id = s.conversation_id
 WHERE s.started_at >= @range_from AND s.started_at < @range_until
   AND (sqlc.narg(policy_id)::uuid IS NULL OR s.policy_id = sqlc.narg(policy_id))
   AND (sqlc.narg(inbox_id)::uuid IS NULL OR c.inbox_id = sqlc.narg(inbox_id))
   AND (sqlc.narg(team_id)::uuid IS NULL OR c.team_id = sqlc.narg(team_id))
   AND (sqlc.narg(agent_id)::uuid IS NULL OR c.assignee_id = sqlc.narg(agent_id));

-- name: ReportMisses :many
-- The misses of the range, newest first (Chatwoot lists them in no order).
SELECT m.kind, m.missed_at, m.due_at, m.conversation_id, c.number AS conversation_number, m.policy_id,
       s.policy_name, m.inbox_id, m.team_id, m.assignee_id, COALESCE(k.name, '')::text AS contact_name
  FROM sla_misses m
  JOIN conversation_slas s ON s.tenant_id = m.tenant_id AND s.id = m.conversation_sla_id
  JOIN conversations c ON c.tenant_id = m.tenant_id AND c.id = m.conversation_id
  LEFT JOIN contacts k ON k.tenant_id = c.tenant_id AND k.id = c.contact_id
 WHERE m.missed_at >= @range_from AND m.missed_at < @range_until
   AND (sqlc.narg(policy_id)::uuid IS NULL OR m.policy_id = sqlc.narg(policy_id))
   AND (sqlc.narg(inbox_id)::uuid IS NULL OR m.inbox_id = sqlc.narg(inbox_id))
   AND (sqlc.narg(team_id)::uuid IS NULL OR m.team_id = sqlc.narg(team_id))
   AND (sqlc.narg(agent_id)::uuid IS NULL OR m.assignee_id = sqlc.narg(agent_id))
 ORDER BY m.missed_at DESC, m.conversation_id
 LIMIT @row_limit;

-- name: ReportMissCount :one
SELECT count(*)::bigint FROM sla_misses m
 WHERE m.missed_at >= @range_from AND m.missed_at < @range_until
   AND (sqlc.narg(policy_id)::uuid IS NULL OR m.policy_id = sqlc.narg(policy_id))
   AND (sqlc.narg(inbox_id)::uuid IS NULL OR m.inbox_id = sqlc.narg(inbox_id))
   AND (sqlc.narg(team_id)::uuid IS NULL OR m.team_id = sqlc.narg(team_id))
   AND (sqlc.narg(agent_id)::uuid IS NULL OR m.assignee_id = sqlc.narg(agent_id));

-- name: CompanyTimeZone :one
SELECT time_zone FROM tenants WHERE id = @tenant_id;

-- name: AtRisk :many
-- Spec 0034 §9: the conversations whose running SLA has a target missed or due before @soon
-- that still waits on the company (no first reply yet, the contact waiting, or not resolved).
SELECT s.conversation_id
FROM conversation_slas s
JOIN conversations c ON c.tenant_id = s.tenant_id AND c.id = s.conversation_id
WHERE s.ended_at IS NULL
  AND ((s.first_response_status IN ('running', 'missed') AND s.first_response_due_at <= @soon AND c.cycle_replied_at IS NULL)
    OR (s.next_response_status IN ('running', 'missed') AND s.next_response_due_at <= @soon AND c.awaiting_reply_since IS NOT NULL)
    OR (s.resolution_status IN ('running', 'missed') AND s.resolution_due_at <= @soon))
ORDER BY s.conversation_id
LIMIT @row_limit;

-- name: Breached :many
-- Spec 0038: the conversations whose running SLA already missed a target (the filter "sla is
-- breached").
SELECT conversation_id FROM conversation_slas
WHERE ended_at IS NULL
  AND (first_response_status = 'missed' OR next_response_status = 'missed' OR resolution_status = 'missed')
ORDER BY conversation_id
LIMIT @row_limit;
