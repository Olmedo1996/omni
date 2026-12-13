-- Every query filters by tenant_id even though RLS filters too.

-- name: AllocateSeq :one
-- Hands out the next position. The caller already holds the row lock (LockConversation,
-- ActiveForPair…), so two messages never get the same one.
UPDATE conversations
SET last_seq = last_seq + 1,
    last_incoming_seq = CASE WHEN @incoming::boolean THEN last_seq + 1 ELSE last_incoming_seq END,
    last_activity_at = CASE WHEN @touch::boolean THEN @now::timestamptz ELSE last_activity_at END,
    updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING last_seq;

-- name: InsertMessage :one
INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, sender_id,
                      client_message_id, connection_id, provider_message_id, delivery_status, created_at, updated_at)
VALUES (@id, @tenant_id, @conversation_id, @seq, @direction, @kind, @body, @sender_type, @sender_id,
        @client_message_id, @connection_id, @provider_message_id, @delivery_status, @now, @now)
RETURNING *;

-- name: MessageByClientID :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND client_message_id = @client_message_id;

-- name: MessageByProviderID :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND provider_message_id = @provider_message_id;

-- name: GetMessage :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockMessage :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ListMessages :many
-- Keyset on seq, newest first; @before = 0 starts from the latest.
SELECT * FROM messages
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id
  AND (@before::bigint = 0 OR seq < @before::bigint)
ORDER BY seq DESC
LIMIT @page_size;

-- name: MarkDispatched :one
-- The provider accepted the message. Never moves a message that already advanced.
UPDATE messages
SET provider_message_id = @provider_message_id, connection_id = @connection_id,
    delivery_status = CASE WHEN delivery_status = 'pending' THEN 'sent' ELSE delivery_status END,
    updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: MarkFailed :exec
UPDATE messages SET delivery_status = 'failed', failure_code = @failure_code, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND delivery_status IN ('pending', 'unknown');

-- name: AdvanceDelivery :one
-- Delivery states only move forward: sent < delivered < read. failed applies only before
-- the provider confirmed anything. A late or repeated state changes nothing (no row).
UPDATE messages
SET delivery_status = @status, failure_code = CASE WHEN @status::text = 'failed' THEN @failure_code ELSE failure_code END,
    updated_at = @now
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND provider_message_id = @provider_message_id
  AND direction = 'outgoing' AND kind = 'message'
  AND (CASE delivery_status WHEN 'pending' THEN 0 WHEN 'unknown' THEN 0 WHEN 'sent' THEN 1 WHEN 'delivered' THEN 2 WHEN 'read' THEN 3 ELSE 9 END)
    < (CASE @status::text WHEN 'sent' THEN 1 WHEN 'delivered' THEN 2 WHEN 'read' THEN 3 WHEN 'failed' THEN 1 ELSE 9 END)
  AND (@status::text <> 'failed' OR delivery_status IN ('pending', 'unknown'))
RETURNING *;
