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

-- name: CompanyTags :many
-- The most used tags of the company, over every inbox (spec 0040: what AI classification
-- may choose from).
SELECT tag FROM conversation_tags
WHERE tenant_id = @tenant_id
GROUP BY tag
ORDER BY count(*) DESC, tag
LIMIT sqlc.arg(max);

-- name: SetConversationAttributes :one
-- Spec 0038 §6: only the keys sent change, under the row lock; the version does not move.
UPDATE conversations
SET custom_attributes = (custom_attributes || @set::jsonb) - @unset::text[], updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: CountConversationAttribute :one
SELECT count(*) FROM conversations
WHERE tenant_id = @tenant_id AND custom_attributes @? (@path::text)::jsonpath;

-- name: CountConversationAttributeOptions :one
SELECT count(*) FROM conversations
WHERE tenant_id = @tenant_id AND custom_attributes ->> @key::text = ANY (@options::text[]);

-- name: PurgeConversationAttribute :execrows
-- Removes a deleted attribute from a batch of conversations (spec 0038 §5.5).
UPDATE conversations AS t SET custom_attributes = t.custom_attributes - @key::text
WHERE t.tenant_id = @tenant_id AND t.id IN (
    SELECT b.id FROM conversations AS b
    WHERE b.tenant_id = @tenant_id AND b.custom_attributes @? (@path::text)::jsonpath
    ORDER BY b.id
    LIMIT @lim
    -- No SKIP LOCKED: a row another transaction holds would be left with the value for good.
    FOR UPDATE
);

-- name: SetTone :one
-- Spec 0058: keeps the tone read up to the contact's message seq, only when it is newer than
-- the one kept, so two readings that cross never go back. Returns no row otherwise.
UPDATE conversations
SET tone = @tone, tone_urgent = @urgent, tone_reason = sqlc.narg(reason)::text, tone_seq = @seq, tone_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND tone_seq < @seq
RETURNING *;

-- name: RaiseTonePriority :one
-- Spec 0058: the AI raises the priority it asked for, only from the priority and version it
-- read: a person who changed it in the meantime wins.
UPDATE conversations
SET priority = @priority, tone_raised_to = @priority, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND priority = @from_priority AND version = @expected_version
RETURNING *;
