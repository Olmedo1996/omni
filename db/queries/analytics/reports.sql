-- Spec 0033: reports. Facts (report_events) come from triggers; the rollup job recomputes
-- the daily aggregates (report_daily) of the days that have facts not rolled up yet.

-- name: SetReportTimeout :exec
-- Bounds every query of the transaction (§6). Local: it ends with the transaction.
SELECT set_config('statement_timeout', @value::text, true);

-- name: Companies :many
-- Runs without a company: tenants is a global table, while row level security hides the
-- facts of every company there. Each company is then looked at in its own transaction.
SELECT id FROM tenants ORDER BY id;

-- name: LockPendingFacts :many
-- The facts of the company not rolled up yet, oldest days first. SKIP LOCKED: two runs take
-- different facts; the days they share are serialised by LockDays.
SELECT kind, source_id, day, inbox_id, started_at, occurred_at, seconds
FROM report_events
WHERE tenant_id = @tenant_id AND NOT rolled
ORDER BY day
LIMIT @lim
FOR UPDATE SKIP LOCKED;

-- name: SetBusinessSeconds :exec
UPDATE report_events e
SET business_seconds = v.business
FROM (SELECT unnest(@kinds::text[]) AS kind, unnest(@source_ids::uuid[]) AS source_id,
             unnest(@business::float8[]) AS business) AS v
WHERE e.tenant_id = @tenant_id AND e.kind = v.kind AND e.source_id = v.source_id;

-- name: EnsureDays :exec
INSERT INTO report_days (tenant_id, day, computed_at)
SELECT @tenant_id, d, now() FROM unnest(@days::date[]) AS d
ON CONFLICT DO NOTHING;

-- name: LockDays :many
-- One recomputation of a day at a time; in day order so two runs never deadlock.
SELECT day FROM report_days
WHERE tenant_id = @tenant_id AND day = ANY(@days::date[])
ORDER BY day
FOR UPDATE;

-- name: DeleteDaily :exec
DELETE FROM report_daily WHERE tenant_id = @tenant_id AND day = ANY(@days::date[]);

-- name: InsertDaily :exec
-- Every fact of the days, per company, per agent, per team and per inbox (§5.2). A fact
-- without agent or team only counts in the others.
INSERT INTO report_daily (tenant_id, day, dimension, dimension_id, metric, count, sum_seconds, sum_business_seconds)
SELECT e.tenant_id, e.day,
       CASE WHEN GROUPING(e.agent_id) = 0 THEN 'agent'
            WHEN GROUPING(e.team_id) = 0 THEN 'team'
            WHEN GROUPING(e.inbox_id) = 0 THEN 'inbox'
            ELSE 'all' END,
       COALESCE(CASE WHEN GROUPING(e.agent_id) = 0 THEN e.agent_id
                     WHEN GROUPING(e.team_id) = 0 THEN e.team_id
                     WHEN GROUPING(e.inbox_id) = 0 THEN e.inbox_id END,
                '00000000-0000-0000-0000-000000000000'::uuid),
       e.kind, count(*), COALESCE(sum(e.seconds), 0), COALESCE(sum(COALESCE(e.business_seconds, e.seconds)), 0)
FROM report_events e
WHERE e.tenant_id = @tenant_id AND e.day = ANY(@days::date[])
GROUP BY GROUPING SETS ((e.tenant_id, e.day, e.kind), (e.tenant_id, e.day, e.kind, e.agent_id),
                        (e.tenant_id, e.day, e.kind, e.team_id), (e.tenant_id, e.day, e.kind, e.inbox_id))
HAVING NOT (GROUPING(e.agent_id) = 0 AND e.agent_id IS NULL)
   AND NOT (GROUPING(e.team_id) = 0 AND e.team_id IS NULL);

-- name: MarkRolled :exec
UPDATE report_events e
SET rolled = true
FROM (SELECT unnest(@kinds::text[]) AS kind, unnest(@source_ids::uuid[]) AS source_id) AS v
WHERE e.tenant_id = @tenant_id AND e.kind = v.kind AND e.source_id = v.source_id;

-- name: TouchDays :exec
UPDATE report_days SET computed_at = @now WHERE tenant_id = @tenant_id AND day = ANY(@days::date[]);

-- name: Totals :many
-- The sums of a range for one dimension ('all' with the nil id, or one agent, team or inbox).
SELECT metric, sum(count)::bigint AS count, sum(sum_seconds)::float8 AS sum_seconds,
       sum(sum_business_seconds)::float8 AS sum_business_seconds
FROM report_daily
WHERE tenant_id = @tenant_id AND dimension = @dimension AND dimension_id = @dimension_id
  AND day BETWEEN @since::date AND @until::date
GROUP BY metric;

-- name: Series :many
-- The days of one metric of a range, for the chart.
SELECT day, count, sum_seconds, sum_business_seconds
FROM report_daily
WHERE tenant_id = @tenant_id AND dimension = @dimension AND dimension_id = @dimension_id
  AND metric = @metric AND day BETWEEN @since::date AND @until::date
ORDER BY day;

-- name: Table :many
-- The sums of a range per agent, team or inbox.
SELECT dimension_id, metric, sum(count)::bigint AS count, sum(sum_seconds)::float8 AS sum_seconds,
       sum(sum_business_seconds)::float8 AS sum_business_seconds
FROM report_daily
WHERE tenant_id = @tenant_id AND dimension = @dimension AND day BETWEEN @since::date AND @until::date
GROUP BY dimension_id, metric;

-- name: Medians :many
-- The median of each time metric of a range, from the facts (§5.6). At most one of agent,
-- team and inbox narrows them.
SELECT kind,
       percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds)::float8 AS median,
       percentile_cont(0.5) WITHIN GROUP (ORDER BY COALESCE(business_seconds, seconds))::float8 AS median_business
FROM report_events
WHERE tenant_id = @tenant_id AND kind IN ('first_response', 'reply', 'conversation_resolved')
  AND occurred_at >= @since AND occurred_at < @until AND seconds IS NOT NULL
  AND (sqlc.narg(agent_id)::uuid IS NULL OR agent_id = sqlc.narg(agent_id)::uuid)
  AND (sqlc.narg(team_id)::uuid IS NULL OR team_id = sqlc.narg(team_id)::uuid)
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR inbox_id = sqlc.narg(inbox_id)::uuid)
GROUP BY kind;

-- name: LastComputed :one
SELECT COALESCE(max(computed_at), 'epoch'::timestamptz)::timestamptz AS computed_at FROM report_days
WHERE tenant_id = @tenant_id AND day BETWEEN @since::date AND @until::date;

-- name: Live :one
-- The conversations now (§5.5), narrowed to a team or an inbox.
SELECT count(*) FILTER (WHERE status = 'open')::bigint AS open,
       count(*) FILTER (WHERE status = 'open' AND (cycle_replied_at IS NULL OR awaiting_reply_since IS NOT NULL))::bigint AS unattended,
       count(*) FILTER (WHERE status = 'open' AND assignee_id IS NULL)::bigint AS unassigned,
       count(*) FILTER (WHERE status = 'pending')::bigint AS pending,
       count(*) FILTER (WHERE status = 'snoozed')::bigint AS snoozed
FROM conversations
WHERE tenant_id = @tenant_id AND status IN ('open', 'pending', 'snoozed')
  AND (sqlc.narg(team_id)::uuid IS NULL OR team_id = sqlc.narg(team_id)::uuid)
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR inbox_id = sqlc.narg(inbox_id)::uuid);

-- name: LiveAgents :many
-- Each member, its presence (online or busy only while its app answers) and its open
-- conversations now.
SELECT m.user_id, u.display_name,
       CASE WHEN a.last_seen_at >= @stale_before::timestamptz THEN a.status ELSE 'offline' END::text AS presence,
       count(c.id) FILTER (WHERE c.status = 'open')::bigint AS open,
       count(c.id) FILTER (WHERE c.status = 'open' AND (c.cycle_replied_at IS NULL OR c.awaiting_reply_since IS NOT NULL))::bigint AS unattended
FROM memberships m
JOIN users u ON u.id = m.user_id
LEFT JOIN agent_availability a ON a.tenant_id = m.tenant_id AND a.user_id = m.user_id
LEFT JOIN conversations c ON c.tenant_id = m.tenant_id AND c.assignee_id = m.user_id AND c.status = 'open'
  AND (sqlc.narg(team_id)::uuid IS NULL OR c.team_id = sqlc.narg(team_id)::uuid)
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR c.inbox_id = sqlc.narg(inbox_id)::uuid)
WHERE m.tenant_id = @tenant_id
GROUP BY m.user_id, u.display_name, a.last_seen_at, a.status
ORDER BY open DESC, u.display_name;

-- name: LiveTeams :many
SELECT t.id, t.name,
       count(c.id)::bigint AS open,
       count(c.id) FILTER (WHERE c.cycle_replied_at IS NULL OR c.awaiting_reply_since IS NOT NULL)::bigint AS unattended,
       count(c.id) FILTER (WHERE c.assignee_id IS NULL)::bigint AS unassigned
FROM teams t
LEFT JOIN conversations c ON c.tenant_id = t.tenant_id AND c.team_id = t.id AND c.status = 'open'
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR c.inbox_id = sqlc.narg(inbox_id)::uuid)
WHERE t.tenant_id = @tenant_id
GROUP BY t.id, t.name
ORDER BY open DESC, t.name;

-- name: AgentNames :many
-- The names of the agents of a table; member says whether they are still in the company.
SELECT u.id, u.display_name,
       EXISTS (SELECT 1 FROM memberships m WHERE m.tenant_id = @tenant_id AND m.user_id = u.id) AS member
FROM users u WHERE u.id = ANY(@ids::uuid[]);

-- name: TeamNames :many
SELECT id, name FROM teams WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: InboxNames :many
SELECT id, name::text AS name, (archived_at IS NOT NULL)::boolean AS archived
FROM inboxes WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: CompanyTimeZone :one
SELECT time_zone FROM tenants WHERE id = @tenant_id;

-- name: RawTotals :many
-- The sums of a range from the facts, for two or three filters at once (the daily
-- aggregates have one dimension each).
SELECT kind AS metric, count(*)::bigint AS count, COALESCE(sum(seconds), 0)::float8 AS sum_seconds,
       COALESCE(sum(COALESCE(business_seconds, seconds)), 0)::float8 AS sum_business_seconds
FROM report_events
WHERE tenant_id = @tenant_id AND day BETWEEN @since::date AND @until::date
  AND (sqlc.narg(agent_id)::uuid IS NULL OR agent_id = sqlc.narg(agent_id)::uuid)
  AND (sqlc.narg(team_id)::uuid IS NULL OR team_id = sqlc.narg(team_id)::uuid)
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR inbox_id = sqlc.narg(inbox_id)::uuid)
GROUP BY kind;

-- name: RawSeries :many
SELECT day, count(*)::bigint AS count, COALESCE(sum(seconds), 0)::float8 AS sum_seconds,
       COALESCE(sum(COALESCE(business_seconds, seconds)), 0)::float8 AS sum_business_seconds
FROM report_events
WHERE tenant_id = @tenant_id AND kind = @kind AND day BETWEEN @since::date AND @until::date
  AND (sqlc.narg(agent_id)::uuid IS NULL OR agent_id = sqlc.narg(agent_id)::uuid)
  AND (sqlc.narg(team_id)::uuid IS NULL OR team_id = sqlc.narg(team_id)::uuid)
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR inbox_id = sqlc.narg(inbox_id)::uuid)
GROUP BY day;

-- name: AssistantOutcomes :many
-- Spec 0048 §9: each attention of the AI assistant that started in [since, until), by how it
-- ended: the first handoff or stop of the conversation after it, or none (it still attends,
-- or it ended by a resolution, a snooze or an assignment, or started again). end_kind ''
-- means none.
WITH starts AS (
    SELECT e.conversation_id, e.created_at, e.id
    FROM conversation_events e
    JOIN conversations c ON c.tenant_id = e.tenant_id AND c.id = e.conversation_id
    WHERE e.tenant_id = @tenant_id AND e.kind = 'assistant_started'
      AND e.created_at >= @since::timestamptz AND e.created_at < @until::timestamptz
      AND (sqlc.narg(team_id)::uuid IS NULL OR c.team_id = sqlc.narg(team_id)::uuid)
      AND (sqlc.narg(inbox_id)::uuid IS NULL OR c.inbox_id = sqlc.narg(inbox_id)::uuid)
)
SELECT CASE WHEN n.kind IN ('assistant_handoff', 'assistant_stopped') THEN n.kind ELSE '' END::text AS end_kind,
       CASE WHEN n.kind IN ('assistant_handoff', 'assistant_stopped') THEN COALESCE(n.reason, '') ELSE '' END::text AS reason,
       count(*)::bigint AS count
FROM starts s
LEFT JOIN LATERAL (
    SELECT x.kind, x.reason
    FROM conversation_events x
    WHERE x.tenant_id = @tenant_id AND x.conversation_id = s.conversation_id
      AND x.kind IN ('assistant_started', 'assistant_handoff', 'assistant_stopped')
      AND (x.created_at, x.id) > (s.created_at, s.id)
    ORDER BY x.created_at, x.id
    LIMIT 1
) n ON true
GROUP BY 1, 2;

-- name: ToneByConversation :many
-- Spec 0076: the conversations created in [since, until) by the customer's tone as the AI last
-- read it ('none' before any reading) and its urgency, with how many are resolved and the
-- average seconds to the first reply of the ones answered.
SELECT c.tone::text AS tone, c.tone_urgent,
       count(*)::bigint AS conversations,
       count(*) FILTER (WHERE c.status = 'resolved')::bigint AS resolved,
       count(c.first_reply_at)::bigint AS replied,
       COALESCE(avg(EXTRACT(EPOCH FROM (c.first_reply_at - c.created_at)))
                FILTER (WHERE c.first_reply_at IS NOT NULL), 0)::float8 AS reply_seconds
FROM conversations c
WHERE c.tenant_id = @tenant_id
  AND c.created_at >= @since::timestamptz AND c.created_at < @until::timestamptz
  AND (sqlc.narg(team_id)::uuid IS NULL OR c.team_id = sqlc.narg(team_id)::uuid)
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR c.inbox_id = sqlc.narg(inbox_id)::uuid)
GROUP BY 1, 2;

-- name: TonePriorityRaises :one
-- Spec 0076: how many times the AI raised a priority for the tone in [since, until).
SELECT count(*)::bigint
FROM conversation_events e
JOIN conversations c ON c.tenant_id = e.tenant_id AND c.id = e.conversation_id
WHERE e.tenant_id = @tenant_id AND e.kind = 'tone_priority_raised'
  AND e.created_at >= @since::timestamptz AND e.created_at < @until::timestamptz
  AND (sqlc.narg(team_id)::uuid IS NULL OR c.team_id = sqlc.narg(team_id)::uuid)
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR c.inbox_id = sqlc.narg(inbox_id)::uuid);
