-- Spec 0056 part 2: a custom role with the scope "participating" sees the conversations where
-- its member wrote a message or a note. This index answers that without reading every message
-- of the conversation.

-- +goose Up
CREATE INDEX messages_by_user_sender ON messages (tenant_id, sender_id, conversation_id) WHERE sender_type = 'user';

-- +goose Down
DROP INDEX IF EXISTS messages_by_user_sender;
