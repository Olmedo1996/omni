-- Spec 0039: how a message body is written. 'text' is plain text (contacts, automations, the
-- API and every message before this migration); 'markdown' is the limited Markdown of the
-- composer, which the server converts for each channel when it sends it (ADR-0048).

-- +goose Up

ALTER TABLE messages
    ADD COLUMN format text NOT NULL DEFAULT 'text' CHECK (format IN ('text', 'markdown'));

-- +goose Down

ALTER TABLE messages DROP COLUMN format;
