-- Spec 0051 (second part): what the company sends from Meta's own apps (echoes) is stored as
-- an outgoing message of the channel, and Messenger and Instagram content gets its own types.
--
-- sender_type 'channel': a message the account sent outside omni (no author in omni).
-- content_type 'share' (a shared post, body holds its link), 'story_mention', 'story_reply'
-- and 'deleted' (the contact deleted it: its text is gone).

-- +goose Up
ALTER TABLE messages DROP CONSTRAINT messages_sender_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_sender_type_check
    CHECK (sender_type IN ('contact', 'user', 'system', 'automation', 'assistant', 'channel'));

ALTER TABLE messages DROP CONSTRAINT messages_content_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_content_type_check
    CHECK (content_type IN ('text', 'image', 'audio', 'video', 'document', 'sticker',
                            'location', 'contacts', 'unsupported', 'template',
                            'share', 'story_mention', 'story_reply', 'deleted'));

-- +goose Down
DELETE FROM messages WHERE sender_type = 'channel';
UPDATE messages SET content_type = 'text' WHERE content_type IN ('share', 'story_reply');
UPDATE messages SET content_type = 'image' WHERE content_type = 'story_mention';
UPDATE messages SET content_type = 'unsupported' WHERE content_type = 'deleted';
ALTER TABLE messages DROP CONSTRAINT messages_content_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_content_type_check
    CHECK (content_type IN ('text', 'image', 'audio', 'video', 'document', 'sticker',
                            'location', 'contacts', 'unsupported', 'template'));
ALTER TABLE messages DROP CONSTRAINT messages_sender_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_sender_type_check
    CHECK (sender_type IN ('contact', 'user', 'system', 'automation', 'assistant'));
