-- Spec 0055 part 1: a message can quote another of its conversation. reply_to_message_id is
-- the quoted message when omni has it; reply_to_provider_id keeps the provider's id of a
-- quoted message omni does not have (another chat, or one sent before the inbox existed).

-- +goose Up
ALTER TABLE messages
    ADD COLUMN reply_to_message_id uuid NULL,
    ADD COLUMN reply_to_provider_id text NULL CHECK (length(reply_to_provider_id) BETWEEN 1 AND 255),
    ADD CONSTRAINT messages_reply_to FOREIGN KEY (tenant_id, reply_to_message_id)
        REFERENCES messages (tenant_id, id) ON DELETE SET NULL (reply_to_message_id),
    ADD CONSTRAINT messages_reply_to_self CHECK (reply_to_message_id IS NULL OR reply_to_message_id <> id);
CREATE INDEX messages_reply_to ON messages (tenant_id, reply_to_message_id) WHERE reply_to_message_id IS NOT NULL;

-- +goose Down
DROP INDEX messages_reply_to;
ALTER TABLE messages
    DROP CONSTRAINT messages_reply_to_self,
    DROP CONSTRAINT messages_reply_to,
    DROP COLUMN reply_to_provider_id,
    DROP COLUMN reply_to_message_id;
