-- Spec 0061: public comments of Facebook and Instagram posts. A comment is an incoming
-- message with content_type 'comment' and a row in message_comments; omni's answers to it
-- quote it (reply_to_message_id) and say how they went (comment_reply). A comment has at
-- most one private reply (Meta allows one): the unique private_reply_message_id holds it.

-- +goose Up
ALTER TABLE inboxes ADD COLUMN comments_enabled boolean NOT NULL DEFAULT false;

ALTER TABLE messages DROP CONSTRAINT messages_content_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_content_type_check
    CHECK (content_type IN ('text', 'image', 'audio', 'video', 'document', 'sticker',
                            'location', 'contacts', 'unsupported', 'template',
                            'share', 'story_mention', 'story_reply', 'deleted', 'comment'));
ALTER TABLE messages
    ADD COLUMN comment_reply text NULL CHECK (comment_reply IN ('public', 'private')),
    ADD CONSTRAINT messages_comment_reply_quotes CHECK (comment_reply IS NULL OR
        (direction = 'outgoing' AND kind = 'message' AND reply_to_message_id IS NOT NULL));

CREATE TABLE message_comments (
    message_id               uuid        PRIMARY KEY,
    tenant_id                uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    post_ref                 text        NOT NULL CHECK (length(post_ref) BETWEEN 1 AND 255),
    post_url                 text        NULL CHECK (length(post_url) BETWEEN 9 AND 1024 AND post_url LIKE 'https://%'),
    parent_ref               text        NULL CHECK (length(parent_ref) BETWEEN 1 AND 255),
    hidden                   boolean     NOT NULL DEFAULT false,
    private_reply_message_id uuid        NULL,
    created_at               timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, message_id),
    UNIQUE (private_reply_message_id),
    FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, private_reply_message_id) REFERENCES messages (tenant_id, id)
        ON DELETE SET NULL (private_reply_message_id),
    CONSTRAINT message_comments_not_self CHECK (private_reply_message_id IS NULL OR private_reply_message_id <> message_id)
);
CREATE INDEX message_comments_private_reply ON message_comments (tenant_id, private_reply_message_id)
    WHERE private_reply_message_id IS NOT NULL;

ALTER TABLE message_comments ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_comments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON message_comments
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE message_comments;
UPDATE messages SET comment_reply = NULL;
ALTER TABLE messages DROP CONSTRAINT messages_comment_reply_quotes, DROP COLUMN comment_reply;
UPDATE messages SET content_type = 'text' WHERE content_type = 'comment';
ALTER TABLE messages DROP CONSTRAINT messages_content_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_content_type_check
    CHECK (content_type IN ('text', 'image', 'audio', 'video', 'document', 'sticker',
                            'location', 'contacts', 'unsupported', 'template',
                            'share', 'story_mention', 'story_reply', 'deleted'));
ALTER TABLE inboxes DROP COLUMN comments_enabled;
