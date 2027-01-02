-- Spec 0085: the company's retention. Conversations with the keep tag are never touched.

-- name: CountRetainedConversations :one
SELECT count(*) FROM conversations c
WHERE c.tenant_id = @tenant_id AND c.status = 'resolved' AND c.resolved_at < @before
  AND NOT EXISTS (SELECT 1 FROM conversation_tags t WHERE t.tenant_id = c.tenant_id AND t.conversation_id = c.id AND t.tag = @keep_tag);

-- name: DeleteRetainedConversations :many
-- The oldest first; SKIP LOCKED leaves alone one a person is changing now, for the next run.
DELETE FROM conversations d
WHERE d.tenant_id = @tenant_id AND d.id IN (
    SELECT c.id FROM conversations c
    WHERE c.tenant_id = @tenant_id AND c.status = 'resolved' AND c.resolved_at < @before
      AND NOT EXISTS (SELECT 1 FROM conversation_tags t WHERE t.tenant_id = c.tenant_id AND t.conversation_id = c.id AND t.tag = @keep_tag)
    ORDER BY c.resolved_at, c.id
    LIMIT @max
    FOR UPDATE SKIP LOCKED)
RETURNING d.id;

-- name: CountExpiredFiles :one
SELECT count(*) FROM attachments a
JOIN conversations c ON c.tenant_id = a.tenant_id AND c.id = a.conversation_id
WHERE a.tenant_id = @tenant_id AND a.message_id IS NOT NULL AND a.created_at < @before
  AND NOT EXISTS (SELECT 1 FROM conversation_tags t WHERE t.tenant_id = c.tenant_id AND t.conversation_id = c.id AND t.tag = @keep_tag);

-- name: ExpiredFileMessages :many
-- The messages with files older than @before, the oldest first.
SELECT a.message_id::uuid AS message_id, min(a.created_at)::timestamptz AS oldest FROM attachments a
WHERE a.tenant_id = @tenant_id AND a.message_id IS NOT NULL AND a.created_at < @before
  AND NOT EXISTS (SELECT 1 FROM conversation_tags t WHERE t.tenant_id = a.tenant_id AND t.conversation_id = a.conversation_id AND t.tag = @keep_tag)
GROUP BY a.message_id
ORDER BY oldest, message_id
LIMIT @max;

-- name: MarkFilesExpired :exec
-- The message says its files went with the retention.
UPDATE messages SET redactions = array_append(redactions, 'retention')
WHERE tenant_id = @tenant_id AND id = @id AND NOT ('retention' = ANY(redactions)) AND cardinality(redactions) < 20;
