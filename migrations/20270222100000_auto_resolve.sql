-- Spec 0082: an inbox can resolve by itself the conversations idle for a number of hours.

-- +goose Up
ALTER TABLE inbox_auto_replies
    ADD COLUMN auto_resolve_hours smallint NULL CHECK (auto_resolve_hours BETWEEN 1 AND 2160),
    ADD COLUMN auto_resolve_message text NULL CHECK (char_length(auto_resolve_message) BETWEEN 1 AND 1000),
    -- Also close conversations whose contact waits for a reply (off: never leave one waiting).
    ADD COLUMN auto_resolve_waiting boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE inbox_auto_replies
    DROP COLUMN auto_resolve_waiting, DROP COLUMN auto_resolve_message, DROP COLUMN auto_resolve_hours;
