-- Every query filters by tenant_id even though RLS filters too.

-- name: NextNumber :one
INSERT INTO conversation_counters (tenant_id, last) VALUES (@tenant_id, 1)
ON CONFLICT (tenant_id) DO UPDATE SET last = conversation_counters.last + 1
RETURNING last;

-- name: LockPair :exec
-- Serialises find-or-create for one (inbox, contact) in this transaction. The unique index
-- stays the safety net; this only avoids losing a race in the common case.
SELECT pg_advisory_xact_lock(hashtextextended(@inbox_id::text || ':' || @contact_id::text, 0));

-- name: InsertConversation :one
INSERT INTO conversations (id, tenant_id, number, inbox_id, contact_id, status, last_activity_at, created_at, updated_at, waiting_since)
VALUES (@id, @tenant_id, @number, @inbox_id, @contact_id, 'open', @now, @now, @now, @now)
RETURNING *;

-- name: GetConversation :one
SELECT * FROM conversations WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockConversation :one
SELECT * FROM conversations WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ActiveForPair :one
SELECT * FROM conversations
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND contact_id = @contact_id
  AND status IN ('open', 'pending', 'snoozed')
FOR UPDATE;

-- name: LastResolvedForPair :one
SELECT * FROM conversations
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND contact_id = @contact_id AND status = 'resolved'
ORDER BY resolved_at DESC, id DESC
LIMIT 1
FOR UPDATE;

-- name: SetStatus :one
-- The version check is the optimistic concurrency of ADR-0022; @expected_version = 0 skips
-- it for system transitions that already hold the row lock.
UPDATE conversations
SET status = @status, version = version + 1, updated_at = @now,
    resolved_at = CASE WHEN @status::text = 'resolved' THEN @now::timestamptz ELSE NULL END,
    last_activity_at = CASE WHEN @touch::boolean THEN @now::timestamptz ELSE last_activity_at END,
    -- Spec 0027: back to open without an owner joins the queue now; any change of status
    -- forgets why the last run could not assign it.
    waiting_since = CASE WHEN @status::text = 'open' AND status <> 'open' AND assignee_id IS NULL THEN @now::timestamptz ELSE waiting_since END,
    waiting_reason = CASE WHEN @status::text = status THEN waiting_reason ELSE NULL END,
    -- Spec 0031: snoozing goes through Snooze; any other status forgets the time.
    snoozed_until = NULL,
    -- Spec 0048: the assistant attends only a pending conversation; so does a flow (0063).
    assistant_since = CASE WHEN @status::text = 'pending' THEN assistant_since END,
    flow_run_id = CASE WHEN @status::text = 'pending' THEN flow_run_id END,
    flow_name = CASE WHEN @status::text = 'pending' THEN flow_name END,
    flow_since = CASE WHEN @status::text = 'pending' THEN flow_since END
WHERE tenant_id = @tenant_id AND id = @id AND (@expected_version::int = 0 OR version = @expected_version::int)
RETURNING *;

-- name: Snooze :one
-- Spec 0031: an active conversation snoozed until a time. The caller holds the row lock.
UPDATE conversations
SET status = 'snoozed', snoozed_until = @until, version = version + 1, updated_at = @now,
    waiting_reason = NULL, assistant_since = NULL, flow_run_id = NULL, flow_name = NULL, flow_since = NULL
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DueSnoozed :many
-- The snoozed conversations of the company whose time came, oldest first.
SELECT id FROM conversations
WHERE tenant_id = @tenant_id AND status = 'snoozed' AND snoozed_until <= @now
ORDER BY snoozed_until, id
LIMIT @max;

-- name: TenantsToWake :many
-- Runs without a company: tenants is a global table, while row level security hides the
-- conversations of every company there. Each company then looks for its due conversations in
-- its own transaction.
SELECT id FROM tenants ORDER BY id;

-- name: ListConversations :many
-- Keyset pagination on (last_activity_at, id), newest first. @inbox_ids limits the inboxes
-- the caller can see; empty array = none.
SELECT * FROM conversations
WHERE conversations.tenant_id = @tenant_id
  AND inbox_id = ANY(@inbox_ids::uuid[])
  AND (@status::text = '' OR status = @status::text)
  AND (@filter_inbox::uuid = '00000000-0000-0000-0000-000000000000' OR inbox_id = @filter_inbox::uuid)
  AND (@assignee_filter::text = ''
       OR (@assignee_filter::text = 'unassigned' AND assignee_id IS NULL)
       OR (@assignee_filter::text = 'user' AND assignee_id = @assignee_user::uuid))
  AND (@filter_contact::uuid = '00000000-0000-0000-0000-000000000000' OR contact_id = @filter_contact::uuid)
  -- Spec 0019: '' = any team; 'none' = without a team; 'teams' = one of @team_ids (one team,
  -- or the teams of the person who asks; an empty array matches nothing).
  AND (@team_filter::text = ''
       OR (@team_filter::text = 'none' AND team_id IS NULL)
       OR (@team_filter::text = 'teams' AND team_id = ANY(@team_ids::uuid[])))
  -- Spec 0034: only these conversations (the ones whose SLA is at risk) when @only_ids_set.
  AND (@only_ids_set::boolean = false OR id = ANY(@only_ids::uuid[]))
  AND (@has_cursor::boolean = false OR (last_activity_at, id) < (@cursor_at::timestamptz, @cursor_id::uuid))
  -- Spec 0048: only the conversations the AI assistant attends now.
  AND (@assistant_only::boolean = false OR assistant_since IS NOT NULL)
  -- Spec 0058: only the conversations whose customer sounds negative or has an urgency.
  AND (@upset_only::boolean = false OR tone = 'negative' OR tone_urgent)
  -- Spec 0056: the conversation scope of a custom role. '' or 'all' = every one of the inboxes;
  -- 'unassigned_and_own' = without an owner or owned by @scope_user; 'participating' = owned by
  -- @scope_user or where they wrote a message or a note.
  AND (@scope::text IN ('', 'all')
       OR (@scope::text = 'unassigned_and_own' AND (assignee_id IS NULL OR assignee_id = @scope_user::uuid))
       OR (@scope::text = 'participating' AND (assignee_id = @scope_user::uuid OR EXISTS (
            SELECT 1 FROM messages AS sm
            WHERE sm.tenant_id = conversations.tenant_id AND sm.sender_id = @scope_user::uuid
              AND sm.conversation_id = conversations.id AND sm.sender_type = 'user'))))
ORDER BY last_activity_at DESC, id DESC
LIMIT @page_size;

-- name: CountConversations :one
-- Counts for the tabs of the inbox, over the inboxes the caller can see. One pass, no
-- pagination: it reads only the open and resolved rows of those inboxes.
SELECT
  count(*) FILTER (WHERE status = 'open' AND assignee_id = @user_id::uuid)  AS mine,
  count(*) FILTER (WHERE status = 'open' AND assignee_id IS NULL)           AS unassigned,
  count(*) FILTER (WHERE status = 'open')                                   AS open,
  count(*) FILTER (WHERE status = 'resolved')                               AS resolved
FROM conversations
WHERE conversations.tenant_id = @tenant_id
  AND inbox_id = ANY(@inbox_ids::uuid[])
  -- Spec 0056: the conversation scope of a custom role. '' or 'all' = every one of the inboxes;
  -- 'unassigned_and_own' = without an owner or owned by @scope_user; 'participating' = owned by
  -- @scope_user or where they wrote a message or a note.
  AND (@scope::text IN ('', 'all')
       OR (@scope::text = 'unassigned_and_own' AND (assignee_id IS NULL OR assignee_id = @scope_user::uuid))
       OR (@scope::text = 'participating' AND (assignee_id = @scope_user::uuid OR EXISTS (
            SELECT 1 FROM messages AS sm
            WHERE sm.tenant_id = conversations.tenant_id AND sm.sender_id = @scope_user::uuid
              AND sm.conversation_id = conversations.id AND sm.sender_type = 'user'))));

-- name: InsertEvent :exec
INSERT INTO conversation_events (id, tenant_id, conversation_id, kind, actor_type, actor_id, target_id, created_at, reason, active_count, actor_label, fields)
VALUES (@id, @tenant_id, @conversation_id, @kind, @actor_type, @actor_id, @target_id, @now, sqlc.narg(reason), sqlc.narg(active_count), sqlc.narg(actor_label)::text, sqlc.narg(fields)::text[]);

-- name: ListEvents :many
-- The newest 500, oldest first (spec 0039): a long conversation keeps its latest activity.
SELECT e.* FROM (
    SELECT * FROM conversation_events
    WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id
    ORDER BY created_at DESC, id DESC
    LIMIT 500
) AS e
ORDER BY e.created_at, e.id;

-- name: MarkRead :exec
-- Monotonic: the position only moves forward, so two tabs or a late request never mark
-- messages unread again.
INSERT INTO conversation_reads (tenant_id, conversation_id, user_id, last_seen_seq, updated_at)
VALUES (@tenant_id, @conversation_id, @user_id, @seq, @now)
ON CONFLICT (conversation_id, user_id) DO UPDATE
SET last_seen_seq = GREATEST(conversation_reads.last_seen_seq, EXCLUDED.last_seen_seq), updated_at = EXCLUDED.updated_at;

-- name: UnreadCounts :many
-- Spec 0039: messages of the contact after the read position of the person, up to 99 per
-- conversation (the list shows "99+"). Only conversations with something unread come back.
SELECT c.id AS conversation_id,
       (SELECT count(*) FROM (
            SELECT 1 FROM messages AS m
            WHERE m.tenant_id = @tenant_id AND m.conversation_id = c.id AND m.direction = 'incoming'
              AND m.seq > COALESCE(r.last_seen_seq, 0)
            LIMIT 99) AS u)::int AS unread
FROM conversations AS c
LEFT JOIN conversation_reads AS r
       ON r.tenant_id = @tenant_id AND r.conversation_id = c.id AND r.user_id = @user_id
WHERE c.tenant_id = @tenant_id AND c.id = ANY(@ids::uuid[])
  AND c.last_incoming_seq > COALESCE(r.last_seen_seq, 0);

-- name: Touch :exec
-- A new message changes what an agent saw, so it bumps the version: a resolve decided on
-- the old version fails with 409 and the message wins (DOMAIN_MODEL §6).
UPDATE conversations SET last_activity_at = @now, updated_at = @now, version = version + 1
WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetAssignee :one
-- The caller holds the row lock and decided who may do it; NULL puts the conversation back
-- in the queue. Bumps version so a stale "resolve" or "assign" of another tab is a conflict.
UPDATE conversations
SET assignee_id = NULLIF(@assignee_id::uuid, '00000000-0000-0000-0000-000000000000'::uuid),
    assigned_at = CASE WHEN @assignee_id::uuid = '00000000-0000-0000-0000-000000000000'::uuid THEN NULL ELSE @now::timestamptz END,
    -- Spec 0027: back in the queue, it waits from now; with an owner it waits no more.
    waiting_since = CASE WHEN @assignee_id::uuid = '00000000-0000-0000-0000-000000000000'::uuid THEN @now::timestamptz ELSE NULL END,
    waiting_reason = NULL,
    -- Spec 0048: an owner ends the assistant's attention; a conversation it left pending
    -- is open for that person.
    status = CASE WHEN (assistant_since IS NOT NULL OR flow_since IS NOT NULL)
                       AND @assignee_id::uuid <> '00000000-0000-0000-0000-000000000000'::uuid
                  THEN 'open' ELSE status END,
    assistant_since = CASE WHEN @assignee_id::uuid = '00000000-0000-0000-0000-000000000000'::uuid THEN assistant_since END,
    -- Spec 0063: an owner ends a flow's attention too.
    flow_run_id = CASE WHEN @assignee_id::uuid = '00000000-0000-0000-0000-000000000000'::uuid THEN flow_run_id END,
    flow_name = CASE WHEN @assignee_id::uuid = '00000000-0000-0000-0000-000000000000'::uuid THEN flow_name END,
    flow_since = CASE WHEN @assignee_id::uuid = '00000000-0000-0000-0000-000000000000'::uuid THEN flow_since END,
    version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: StartAssistant :one
-- Spec 0048: the assistant attends an active conversation without an owner, which waits as
-- pending. The caller holds the row lock.
UPDATE conversations
SET status = 'pending', assistant_since = @now::timestamptz, assistant_replies = 0, assistant_seq = 0,
    snoozed_until = NULL, waiting_reason = NULL, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND assignee_id IS NULL AND status IN ('open', 'pending')
  AND flow_since IS NULL
RETURNING *;

-- name: StartFlow :one
-- Spec 0063: a flow attends an active conversation without an owner nor the assistant,
-- which waits as pending. The caller holds the row lock.
UPDATE conversations
SET status = 'pending', flow_run_id = @run_id::uuid, flow_name = @flow_name::text, flow_since = @now::timestamptz,
    snoozed_until = NULL, waiting_reason = NULL, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND assignee_id IS NULL AND status IN ('open', 'pending')
  AND assistant_since IS NULL AND flow_since IS NULL
RETURNING *;

-- name: EndFlow :one
-- Spec 0063: the flow ends; the conversation is open in the queue (a last block that resolves
-- resolves it after, through the use case). The caller holds the row lock.
UPDATE conversations
SET status = 'open', flow_run_id = NULL, flow_name = NULL, flow_since = NULL,
    waiting_since = @now::timestamptz, waiting_reason = NULL, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND flow_run_id = @run_id::uuid
RETURNING *;

-- name: AssistantReplied :one
-- Spec 0048: one more reply of the assistant, to the customer's messages up to @seq. The
-- caller holds the row lock.
UPDATE conversations
SET assistant_replies = assistant_replies + 1, assistant_seq = GREATEST(assistant_seq, @seq::bigint),
    version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND assistant_since IS NOT NULL
RETURNING *;

-- name: EndAssistant :one
-- Spec 0048: the assistant hands over or is stopped; the conversation is open in the queue.
-- The caller holds the row lock.
UPDATE conversations
SET status = 'open', assistant_since = NULL, waiting_since = @now::timestamptz, waiting_reason = NULL,
    version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND assistant_since IS NOT NULL
RETURNING *;

-- name: SetTeam :one
-- Spec 0019. The caller holds the row lock and decided who may do it; NULL takes the team
-- away. Bumps version so a stale change of another tab is a conflict.
UPDATE conversations
SET team_id = NULLIF(@team_id::uuid, '00000000-0000-0000-0000-000000000000'::uuid),
    version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: ListConversationsByIDs :many
-- Spec 0030: the conversations of a list of notices (no permission here: the caller filtered).
SELECT * FROM conversations WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: CountForContact :one
-- Spec 0031: how many conversations the contact has in the company.
SELECT count(*) FROM conversations WHERE tenant_id = @tenant_id AND contact_id = @contact_id;

-- name: RecentConversationIDs :many
-- Spec 0031: the latest conversations of the company, to test a rule.
SELECT id FROM conversations WHERE tenant_id = @tenant_id ORDER BY last_activity_at DESC, id DESC LIMIT @max;

-- name: EmailSubjects :many
-- The subject of the newest email of each conversation that has one (spec 0039 §9): the list
-- shows it as the second line of an email conversation.
SELECT DISTINCT ON (m.conversation_id) m.conversation_id, e.subject
FROM messages AS m
JOIN message_emails AS e ON e.tenant_id = m.tenant_id AND e.message_id = m.id
WHERE m.tenant_id = @tenant_id AND m.conversation_id = ANY(@ids::uuid[]) AND m.kind = 'message' AND e.subject <> ''
ORDER BY m.conversation_id, m.seq DESC;

-- name: LastOwnershipKind :one
-- Spec 0048: how the conversation got its owner, or lost it, last.
SELECT kind FROM conversation_events
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id
  AND kind IN ('claimed', 'assigned', 'transferred', 'unassigned', 'auto_assigned', 'returned_to_queue')
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: WroteIn :one
-- Spec 0056: whether the person wrote a message or a note in the conversation.
SELECT EXISTS (
    SELECT 1 FROM messages
    WHERE tenant_id = @tenant_id AND sender_id = @user_id::uuid AND conversation_id = @conversation_id AND sender_type = 'user'
) AS wrote;

-- name: AssistantAttendedThisCycle :one
-- Spec 0064: whether the AI assistant attended the conversation since it was last opened
-- (created or reopened).
SELECT EXISTS (
    SELECT 1 FROM conversation_events s
    WHERE s.tenant_id = @tenant_id AND s.conversation_id = @conversation_id AND s.kind = 'assistant_started'
      AND s.created_at >= COALESCE((
          SELECT max(o.created_at) FROM conversation_events o
          WHERE o.tenant_id = @tenant_id AND o.conversation_id = @conversation_id AND o.kind IN ('created', 'reopened')
      ), '-infinity'::timestamptz)
)::bool;

-- name: CountContactConversationsByInbox :many
-- Spec 0065: how many conversations of a contact each inbox the caller can see holds, with the
-- same conversation scope as the list.
SELECT inbox_id, count(*)::bigint AS total
FROM conversations
WHERE conversations.tenant_id = @tenant_id
  AND contact_id = @contact_id
  AND inbox_id = ANY(@inbox_ids::uuid[])
  AND (@scope::text IN ('', 'all')
       OR (@scope::text = 'unassigned_and_own' AND (assignee_id IS NULL OR assignee_id = @scope_user::uuid))
       OR (@scope::text = 'participating' AND (assignee_id = @scope_user::uuid OR EXISTS (
            SELECT 1 FROM messages AS sm
            WHERE sm.tenant_id = conversations.tenant_id AND sm.sender_id = @scope_user::uuid
              AND sm.conversation_id = conversations.id AND sm.sender_type = 'user'))))
GROUP BY inbox_id;

-- name: AutoResolveDue :many
-- Spec 0082: the open conversations of the inbox with no activity since @before, the oldest
-- first. Without @waiting, those whose contact waits for a reply are left out, and always those
-- with a scheduled message waiting to go.
SELECT c.id FROM conversations c
WHERE c.tenant_id = @tenant_id AND c.inbox_id = @inbox_id AND c.status = 'open' AND c.last_activity_at < @before
  AND (@waiting::boolean OR c.awaiting_reply_since IS NULL)
  -- Spec 0083: a reply scheduled to go keeps the conversation open.
  AND NOT EXISTS (SELECT 1 FROM scheduled_messages s
                  WHERE s.tenant_id = c.tenant_id AND s.conversation_id = c.id AND s.status = 'pending')
ORDER BY c.last_activity_at, c.id
LIMIT @max;
