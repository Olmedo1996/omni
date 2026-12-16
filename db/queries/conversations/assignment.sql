-- Spec 0027: what the automatic assignment (module assignments) needs of conversations,
-- through the root package. Every query filters by tenant_id even though RLS filters too.
-- The queue order is the expression of the index conversations_waiting.

-- name: WaitingIDs :many
-- The queue of an inbox: open, without an owner and with activity since @active_since;
-- priority first, then who waits longest.
SELECT id FROM conversations
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND assignee_id IS NULL AND status = 'open'
  AND last_activity_at >= @active_since::timestamptz
ORDER BY (CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END),
         waiting_since NULLS FIRST, id
LIMIT @max_rows;

-- name: MarkTooOld :many
-- The ones without activity since @active_since are not assigned automatically (rule 6).
UPDATE conversations SET waiting_reason = 'too_old'
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND assignee_id IS NULL AND status = 'open'
  AND last_activity_at < @active_since::timestamptz AND waiting_reason IS DISTINCT FROM 'too_old'
RETURNING id;

-- name: LockWaiting :one
-- The job only takes a conversation that still waits and that nobody else holds: a manual
-- "Tomar" in progress makes it skip it (spec 0027 §6).
SELECT * FROM conversations
WHERE tenant_id = @tenant_id AND id = @id AND assignee_id IS NULL AND status = 'open'
FOR UPDATE SKIP LOCKED;

-- name: LastReturnedBy :one
-- Who last put the conversation back in the queue (rule 7).
SELECT actor_id FROM conversation_events
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND kind = 'unassigned' AND actor_type = 'user'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: Loads :many
-- Active conversations (open and pending) of each person in the company, and how many of
-- them are of the inbox (the limit counts only those). Counted live under the index
-- conversations_assignee: no counter to drift.
SELECT assignee_id::uuid AS user_id,
       count(*) AS total,
       count(*) FILTER (WHERE inbox_id = @inbox_id::uuid) AS in_inbox
FROM conversations
WHERE tenant_id = @tenant_id AND assignee_id = ANY(@user_ids::uuid[]) AND status IN ('open', 'pending')
GROUP BY assignee_id;

-- name: SetWaitingReason :execrows
-- 0 rows: it already had that reason, or it no longer waits.
UPDATE conversations SET waiting_reason = sqlc.narg(reason)
WHERE tenant_id = @tenant_id AND id = @id AND assignee_id IS NULL AND status = 'open'
  AND waiting_reason IS DISTINCT FROM sqlc.narg(reason);

-- name: WaitingByInbox :many
-- How many wait in each inbox of the company (the sweep and its gauge).
SELECT inbox_id, count(*) AS waiting FROM conversations
WHERE tenant_id = @tenant_id AND assignee_id IS NULL AND status = 'open'
GROUP BY inbox_id;

-- name: LockActiveOwnedInInbox :many
-- The active conversations a person owns in an inbox, locked (they lose access to it).
SELECT * FROM conversations
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND assignee_id = @user_id AND status IN ('open', 'pending', 'snoozed')
ORDER BY id
FOR UPDATE;

-- name: ListWaiting :many
-- The queue screen: what waits in an inbox, in the order it will be assigned.
SELECT * FROM conversations
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND assignee_id IS NULL AND status = 'open'
ORDER BY (CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END),
         waiting_since NULLS FIRST, id
LIMIT @max_rows;
