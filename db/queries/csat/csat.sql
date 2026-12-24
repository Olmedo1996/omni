-- Spec 0042: satisfaction surveys. RLS scopes every query to the company of the transaction.

-- name: Settings :one
SELECT * FROM inbox_csat_settings WHERE inbox_id = @inbox_id;

-- name: InsertSettings :one
-- The first save of an inbox (version read 0); a second at once conflicts.
INSERT INTO inbox_csat_settings (tenant_id, inbox_id, enabled, message, window_days, tag_rule, tags, version, updated_by, updated_at)
VALUES (@tenant_id, @inbox_id, @enabled, @message, @window_days, @tag_rule, @tags, 1, @updated_by, @updated_at)
ON CONFLICT (tenant_id, inbox_id) DO NOTHING
RETURNING *;

-- name: UpdateSettings :one
UPDATE inbox_csat_settings SET
    enabled = @enabled, message = @message, window_days = @window_days, tag_rule = @tag_rule, tags = @tags,
    version = version + 1, updated_by = @updated_by, updated_at = @updated_at
WHERE inbox_id = @inbox_id AND version = @version
RETURNING *;

-- name: AnyEnabled :one
SELECT EXISTS (SELECT 1 FROM inbox_csat_settings WHERE enabled);

-- name: Resolution :one
-- What deciding a survey reads of a conversation, under its row lock.
SELECT c.id, c.inbox_id, c.team_id, c.assignee_id, c.status, c.cycle_started_at, c.cycle_replied_at,
       COALESCE((SELECT array_agg(t.tag ORDER BY t.tag) FROM conversation_tags t WHERE t.conversation_id = c.id), '{}')::text[] AS tags,
       COALESCE((SELECT max(s.sent_at) FROM csat_surveys s WHERE s.conversation_id = c.id), 'epoch'::timestamptz)::timestamptz AS last_survey_at
  FROM conversations c WHERE c.id = @id
FOR UPDATE OF c;

-- name: InsertSurvey :one
-- One survey per conversation and cycle: a retry or a second resolution of the cycle inserts nothing.
INSERT INTO csat_surveys (id, tenant_id, conversation_id, cycle_started_at, inbox_id, team_id, assignee_id, token_hash, sent_at, expires_at)
VALUES (@id, @tenant_id, @conversation_id, @cycle_started_at, @inbox_id, @team_id, @assignee_id, @token_hash, @sent_at, @expires_at)
ON CONFLICT (tenant_id, conversation_id, cycle_started_at) DO NOTHING
RETURNING id;

-- name: SetSurveyMessage :exec
UPDATE csat_surveys SET message_id = @message_id WHERE id = @id;

-- name: DeleteSurvey :exec
DELETE FROM csat_surveys WHERE id = @id;

-- name: SurveyByToken :one
SELECT s.id, s.conversation_id, s.inbox_id, s.team_id, s.assignee_id, s.message_id, s.sent_at, s.expires_at,
       r.rating, r.comment, r.created_at AS responded_at, r.updated_at AS response_updated_at
  FROM csat_surveys s LEFT JOIN csat_responses r ON r.survey_id = s.id
 WHERE s.token_hash = @token_hash;

-- name: SurveyByID :one
SELECT s.id, s.conversation_id, s.inbox_id, s.team_id, s.assignee_id, s.message_id, s.sent_at, s.expires_at,
       r.rating, r.comment, r.created_at AS responded_at, r.updated_at AS response_updated_at
  FROM csat_surveys s LEFT JOIN csat_responses r ON r.survey_id = s.id
 WHERE s.id = @id;

-- name: ConversationSurveys :many
SELECT s.id, s.conversation_id, s.inbox_id, s.team_id, s.assignee_id, s.message_id, s.sent_at, s.expires_at,
       r.rating, r.comment, r.created_at AS responded_at, r.updated_at AS response_updated_at
  FROM csat_surveys s LEFT JOIN csat_responses r ON r.survey_id = s.id
 WHERE s.conversation_id = @conversation_id
 ORDER BY s.sent_at DESC
 LIMIT 50;

-- name: Answer :one
-- The answer of an open survey (§6): a closed one inserts and changes nothing.
INSERT INTO csat_responses (survey_id, tenant_id, rating, comment, created_at, updated_at)
SELECT s.id, s.tenant_id, @rating, @comment, @now, @now FROM csat_surveys s
 WHERE s.id = @survey_id AND s.expires_at > @now
ON CONFLICT (survey_id) DO UPDATE SET rating = EXCLUDED.rating, comment = EXCLUDED.comment, updated_at = EXCLUDED.updated_at
RETURNING survey_id, rating, comment, created_at, updated_at;

-- name: TenantName :one
SELECT name FROM tenants WHERE id = @id;

-- name: ReportSent :one
-- Surveys sent in the range, with the filters of the report.
SELECT count(*) FROM csat_surveys s
 WHERE s.sent_at >= @since AND s.sent_at < @until
   AND (cardinality(@inbox_ids::uuid[]) = 0 OR s.inbox_id = ANY(@inbox_ids::uuid[]))
   AND (cardinality(@team_ids::uuid[]) = 0 OR s.team_id = ANY(@team_ids::uuid[]))
   AND (cardinality(@agent_ids::uuid[]) = 0 OR s.assignee_id = ANY(@agent_ids::uuid[]));

-- name: ReportRatings :many
-- Responses to the surveys sent in the range, per rating.
SELECT r.rating, count(*) AS n FROM csat_surveys s JOIN csat_responses r ON r.survey_id = s.id
 WHERE s.sent_at >= @since AND s.sent_at < @until
   AND (cardinality(@inbox_ids::uuid[]) = 0 OR s.inbox_id = ANY(@inbox_ids::uuid[]))
   AND (cardinality(@team_ids::uuid[]) = 0 OR s.team_id = ANY(@team_ids::uuid[]))
   AND (cardinality(@agent_ids::uuid[]) = 0 OR s.assignee_id = ANY(@agent_ids::uuid[]))
 GROUP BY r.rating;

-- name: ReportResponses :many
-- The responses of the range, newest survey first, after a cursor (sent_at, id).
SELECT s.id, s.conversation_id, s.inbox_id, s.team_id, s.assignee_id, s.sent_at,
       r.rating, r.comment, r.updated_at AS responded_at,
       c.number, COALESCE(ct.name, '')::text AS contact_name
  FROM csat_surveys s
  JOIN csat_responses r ON r.survey_id = s.id
  JOIN conversations c ON c.id = s.conversation_id
  LEFT JOIN contacts ct ON ct.id = c.contact_id
 WHERE s.sent_at >= @since AND s.sent_at < @until
   AND (cardinality(@inbox_ids::uuid[]) = 0 OR s.inbox_id = ANY(@inbox_ids::uuid[]))
   AND (cardinality(@team_ids::uuid[]) = 0 OR s.team_id = ANY(@team_ids::uuid[]))
   AND (cardinality(@agent_ids::uuid[]) = 0 OR s.assignee_id = ANY(@agent_ids::uuid[]))
   AND (cardinality(@ratings::smallint[]) = 0 OR r.rating = ANY(@ratings::smallint[]))
   AND (sqlc.narg('after_sent')::timestamptz IS NULL OR (s.sent_at, s.id) < (sqlc.narg('after_sent')::timestamptz, @after_id::uuid))
 ORDER BY s.sent_at DESC, s.id DESC
 LIMIT @lim;

-- name: PurgeUnanswered :execrows
DELETE FROM csat_surveys s
 WHERE s.sent_at < @before AND NOT EXISTS (SELECT 1 FROM csat_responses r WHERE r.survey_id = s.id);

-- name: TenantsWithSurveys :many
SELECT DISTINCT tenant_id FROM csat_surveys;

-- name: TenantLocale :one
SELECT default_locale FROM tenants WHERE id = @id;

-- name: TenantTimeZone :one
SELECT time_zone FROM tenants WHERE id = @id;

-- name: InboxExists :one
SELECT EXISTS (SELECT 1 FROM inboxes WHERE id = @id);
