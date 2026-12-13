-- Spec 0018: priority, free-form tags and the data the inbox list shows at a glance
-- (preview of the last message, who wrote it, when the first reply happened).
--
-- The preview is denormalised on purpose: the list must not read the messages table once per
-- row. It is written in the same transaction that stores the message, under the row lock the
-- sender already holds, so it never disagrees with the timeline. Notes are not previews.

-- +goose Up
ALTER TABLE conversations
    ADD COLUMN priority text NOT NULL DEFAULT 'none' CHECK (priority IN ('none', 'low', 'medium', 'high', 'urgent')),
    ADD COLUMN last_message_preview text NOT NULL DEFAULT '' CHECK (char_length(last_message_preview) <= 160),
    ADD COLUMN last_message_direction text NULL CHECK (last_message_direction IN ('incoming', 'outgoing')),
    ADD COLUMN first_reply_at timestamptz NULL;

-- Tags are free-form words (lowercase, trimmed) so there is no tag catalogue to keep in step.
CREATE TABLE conversation_tags (
    tenant_id       uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid NOT NULL,
    tag             text NOT NULL CHECK (char_length(tag) BETWEEN 1 AND 32 AND tag = lower(btrim(tag))),
    PRIMARY KEY (conversation_id, tag),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
-- Suggestions: the most used tags of a company.
CREATE INDEX conversation_tags_by_tag ON conversation_tags (tenant_id, tag);

ALTER TABLE conversation_tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_tags FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON conversation_tags
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE conversation_tags;
ALTER TABLE conversations
    DROP COLUMN first_reply_at, DROP COLUMN last_message_direction,
    DROP COLUMN last_message_preview, DROP COLUMN priority;
