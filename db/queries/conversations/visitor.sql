-- Spec 0028: what the web widget reads and changes for its visitor (the contact).

-- name: LatestForPair :one
-- The newest conversation of the pair, in any state (the widget shows it).
SELECT * FROM conversations
WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND contact_id = @contact_id
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: ListContactMessages :many
-- The messages the contact may read: never notes. Keyset on seq, newest first; @before = 0
-- starts from the latest and @after only returns newer ones.
SELECT * FROM messages
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND kind = 'message'
  AND (@before::bigint = 0 OR seq < @before::bigint)
  AND seq > @after::bigint
ORDER BY seq DESC
LIMIT @page_size;

-- name: MarkOutgoingRead :many
-- The contact read the conversation up to @up_to: its outgoing messages move to read. A state
-- only moves forward (failed and read stay as they are).
UPDATE messages
SET delivery_status = 'read', updated_at = @now
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id
  AND direction = 'outgoing' AND kind = 'message'
  AND seq <= @up_to::bigint AND delivery_status IN ('pending', 'sent', 'delivered')
RETURNING id, seq;

-- Spec 0037: merging two contacts moves their conversations. The caller holds the lock of
-- both contact rows.

-- name: ActiveInboxConflicts :many
-- The inboxes where both contacts have an active conversation (only one is allowed there).
SELECT DISTINCT a.inbox_id FROM conversations a
JOIN conversations b ON b.tenant_id = a.tenant_id AND b.inbox_id = a.inbox_id
  AND b.contact_id = @b_id AND b.status IN ('open', 'pending', 'snoozed')
WHERE a.tenant_id = @tenant_id AND a.contact_id = @a_id AND a.status IN ('open', 'pending', 'snoozed')
ORDER BY a.inbox_id;

-- name: MoveContactConversations :many
UPDATE conversations SET contact_id = @to_id, updated_at = @now
WHERE tenant_id = @tenant_id AND contact_id = @from_id
RETURNING *;

-- name: MoveContactConversationsByIDs :many
UPDATE conversations SET contact_id = @to_id, updated_at = @now
WHERE tenant_id = @tenant_id AND contact_id = @from_id AND id = ANY(@ids::uuid[])
RETURNING *;

-- name: MoveContactConversationsStartedSince :many
UPDATE conversations SET contact_id = @to_id, updated_at = @now
WHERE tenant_id = @tenant_id AND contact_id = @from_id AND inbox_id = ANY(@inbox_ids::uuid[])
  AND created_at >= @since::timestamptz
RETURNING *;
