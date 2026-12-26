-- Spec 0051 §5.2: an inbox of Messenger or Instagram may answer up to 7 days after the
-- customer's last message with Meta's HUMAN_AGENT tag, only for messages a person writes.
-- The app needs Meta's permission for it, so the inbox turns it on.

-- +goose Up
ALTER TABLE inboxes ADD COLUMN human_agent_tag boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE inboxes DROP COLUMN human_agent_tag;
