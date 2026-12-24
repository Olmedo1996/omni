-- Spec 0031. Every query filters by tenant_id even though RLS filters too.

-- name: ListRules :many
SELECT * FROM automation_rules WHERE tenant_id = @tenant_id ORDER BY position, id;

-- name: ActiveRules :many
SELECT * FROM automation_rules WHERE tenant_id = @tenant_id AND event = @event AND active ORDER BY position, id;

-- name: GetRule :one
SELECT * FROM automation_rules WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountRules :one
SELECT count(*) FROM automation_rules WHERE tenant_id = @tenant_id;

-- name: NextPosition :one
SELECT (coalesce(max(position), 0) + 1)::int FROM automation_rules WHERE tenant_id = @tenant_id;

-- name: InsertRule :one
INSERT INTO automation_rules (id, tenant_id, name, description, event, conditions, actions, position, stop_after_match,
                              active, version, created_by, updated_by, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @description, @event, @conditions, @actions, @position, @stop_after_match,
        @active, 1, @user_id, @user_id, @now, @now)
RETURNING *;

-- name: UpdateRule :one
UPDATE automation_rules
SET name = @name, description = @description, event = @event, conditions = @conditions, actions = @actions,
    stop_after_match = @stop_after_match, version = version + 1, updated_by = @user_id, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: SetRuleActive :one
UPDATE automation_rules
SET active = @active, updated_by = @user_id, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DeleteRule :execrows
DELETE FROM automation_rules WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetRulePosition :exec
UPDATE automation_rules SET position = @position, updated_at = @now WHERE tenant_id = @tenant_id AND id = @id;

-- name: LastActed :many
SELECT rule_id, max(created_at)::timestamptz AS last_acted FROM automation_runs
WHERE tenant_id = @tenant_id AND outcome = 'acted'
GROUP BY rule_id;

-- name: RunOutcome :one
SELECT outcome FROM automation_runs WHERE tenant_id = @tenant_id AND rule_id = @rule_id AND event_id = @event_id;

-- name: GetRunDetailsForUpdate :one
-- The results of a run's actions, locked until the transaction ends (spec 0040: the AI
-- classification writes its result later).
SELECT details FROM automation_runs WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: SetRunDetails :execrows
UPDATE automation_runs SET details = @details WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertRun :execrows
INSERT INTO automation_runs (id, tenant_id, rule_id, rule_name, rule_version, rule_snapshot, event_id, event,
                             conversation_id, depth, outcome, details, created_at)
VALUES (@id, @tenant_id, @rule_id, @rule_name, @rule_version, @rule_snapshot, @event_id, @event,
        @conversation_id, @depth, @outcome, @details, @now)
ON CONFLICT (tenant_id, rule_id, event_id) DO NOTHING;

-- name: ActedSince :one
SELECT count(*) FROM automation_runs
WHERE tenant_id = @tenant_id AND rule_id = @rule_id AND conversation_id = @conversation_id AND outcome = 'acted'
  AND created_at >= @since;

-- name: ListRuns :many
-- Keyset on (created_at, id), newest first; @after_at null starts from the newest.
SELECT r.*, c.number AS conversation_number
FROM automation_runs r
JOIN conversations c ON c.tenant_id = r.tenant_id AND c.id = r.conversation_id
WHERE r.tenant_id = @tenant_id AND r.rule_id = @rule_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (r.created_at, r.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY r.created_at DESC, r.id DESC
LIMIT @max;

-- name: PurgeRuns :execrows
DELETE FROM automation_runs WHERE tenant_id = @tenant_id AND created_at < @before;

-- name: ListTenantIDsForRunPurge :many
-- Runs without a company (RLS off): the companies that have history.
SELECT DISTINCT tenant_id FROM automation_runs;

-- name: GetAutoReplies :one
SELECT * FROM inbox_auto_replies WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id;

-- name: InsertAutoReplies :one
INSERT INTO inbox_auto_replies (tenant_id, inbox_id, time_zone, hours, greeting_message, out_of_office_message, version, updated_by, updated_at)
VALUES (@tenant_id, @inbox_id, sqlc.narg(time_zone)::text, @hours, sqlc.narg(greeting_message)::text,
        sqlc.narg(out_of_office_message)::text, 1, @user_id, @now)
ON CONFLICT (tenant_id, inbox_id) DO NOTHING
RETURNING *;

-- name: UpdateAutoReplies :one
UPDATE inbox_auto_replies
SET time_zone = sqlc.narg(time_zone)::text, hours = @hours, greeting_message = sqlc.narg(greeting_message)::text,
    out_of_office_message = sqlc.narg(out_of_office_message)::text, version = version + 1, updated_by = @user_id, updated_at = @now
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND version = @version
RETURNING *;

-- name: ClaimAutoReply :execrows
INSERT INTO auto_reply_sends (tenant_id, conversation_id, kind, day)
VALUES (@tenant_id, @conversation_id, @kind, @day)
ON CONFLICT DO NOTHING;

-- name: HasWork :one
-- Whether an event of the company has anything to evaluate: an active rule of the event or,
-- for a message, an inbox with an automatic reply.
SELECT EXISTS (SELECT 1 FROM automation_rules r WHERE r.tenant_id = @tenant_id AND r.event = @event AND r.active)
    OR (@with_replies::boolean AND EXISTS (
        SELECT 1 FROM inbox_auto_replies a
        WHERE a.tenant_id = @tenant_id AND (a.greeting_message IS NOT NULL OR a.out_of_office_message IS NOT NULL)));
