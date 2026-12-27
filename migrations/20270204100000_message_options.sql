-- Spec 0062: messages with options (buttons and lists). An outgoing message with options
-- has a row in message_options with its items ([{key, title, description}]) and the option
-- the contact chose last. The contact's answer is an incoming message that quotes it
-- (reply_to_message_id) and says which option it chose (chosen_option_key and _title, the
-- title as it was when sent). Saved replies may carry options too.

-- +goose Up
CREATE TABLE message_options (
    message_id  uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    items       jsonb       NOT NULL CHECK (jsonb_typeof(items) = 'array' AND jsonb_array_length(items) BETWEEN 1 AND 10),
    list_button text        NULL CHECK (char_length(list_button) BETWEEN 1 AND 20),
    chosen_key  text        NULL CHECK (chosen_key ~ '^([1-9]|10)$'),
    chosen_at   timestamptz NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, message_id),
    FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT message_options_chosen CHECK ((chosen_key IS NULL) = (chosen_at IS NULL))
);

ALTER TABLE message_options ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_options FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON message_options
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE messages
    ADD COLUMN chosen_option_key text NULL CHECK (chosen_option_key ~ '^([1-9]|10)$'),
    ADD COLUMN chosen_option_title text NULL CHECK (char_length(chosen_option_title) BETWEEN 1 AND 20),
    ADD CONSTRAINT messages_chosen_option CHECK ((chosen_option_key IS NULL) = (chosen_option_title IS NULL)
        AND (chosen_option_key IS NULL OR (direction = 'incoming' AND kind = 'message')));

ALTER TABLE canned_replies
    ADD COLUMN options jsonb NULL CHECK (options IS NULL OR (jsonb_typeof(options) = 'object'));

-- +goose Down
ALTER TABLE canned_replies DROP COLUMN options;
ALTER TABLE messages DROP CONSTRAINT messages_chosen_option, DROP COLUMN chosen_option_title, DROP COLUMN chosen_option_key;
DROP TABLE message_options;
