-- Spec 0018. Every query filters by tenant_id even though RLS filters too.

-- name: SetPriority :one
-- Optimistic concurrency like every state change (ADR-0022).
UPDATE conversations
SET priority = @priority, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND (@expected_version::int = 0 OR version = @expected_version::int)
RETURNING *;

-- name: SetLastMessage :exec
-- Called under the row lock of the message being stored. Only the first reply of a person
-- sets first_reply_at; it never moves afterwards.
UPDATE conversations
SET last_message_preview = @preview, last_message_direction = @direction,
    first_reply_at = CASE WHEN @is_reply::boolean THEN COALESCE(first_reply_at, @now::timestamptz) ELSE first_reply_at END
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListTagsFor :many
SELECT conversation_id, tag FROM conversation_tags
WHERE tenant_id = @tenant_id AND conversation_id = ANY(@ids::uuid[])
ORDER BY conversation_id, tag;

-- name: DeleteTagsNotIn :exec
DELETE FROM conversation_tags
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND NOT (tag = ANY(@keep::text[]));

-- name: InsertTags :exec
INSERT INTO conversation_tags (tenant_id, conversation_id, tag)
SELECT @tenant_id, @conversation_id, t FROM unnest(@tags::text[]) AS t
ON CONFLICT (conversation_id, tag) DO NOTHING;

-- name: TagSuggestions :many
-- The most used tags over the inboxes the caller can see.
SELECT ct.tag, count(*) AS uses
FROM conversation_tags ct
JOIN conversations c ON c.tenant_id = ct.tenant_id AND c.id = ct.conversation_id
WHERE ct.tenant_id = @tenant_id AND c.inbox_id = ANY(@inbox_ids::uuid[])
GROUP BY ct.tag
ORDER BY uses DESC, ct.tag
LIMIT 50;
