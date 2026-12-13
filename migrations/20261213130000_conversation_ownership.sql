-- Spec 0014: owner of a conversation and who did what in the timeline (ADR-0030).
-- The owner is a member of the company; if the membership goes away the conversation
-- goes back to the queue (assignee_id becomes NULL), it is never blocked.

-- +goose Up
ALTER TABLE conversations
    ADD COLUMN assignee_id uuid NULL,
    ADD COLUMN assigned_at timestamptz NULL,
    ADD CONSTRAINT conversations_assignee_fk FOREIGN KEY (tenant_id, assignee_id)
        REFERENCES memberships (tenant_id, user_id) ON DELETE SET NULL (assignee_id),
    ADD CONSTRAINT conversations_assigned CHECK ((assignee_id IS NULL) = (assigned_at IS NULL));
-- "Mine" and "unassigned" lists.
CREATE INDEX conversations_assignee ON conversations (tenant_id, assignee_id, status, last_activity_at DESC, id DESC);

ALTER TABLE conversation_events
    ADD COLUMN target_id uuid NULL;
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned'));

-- +goose Down
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved'));
ALTER TABLE conversation_events DROP COLUMN target_id;
DROP INDEX conversations_assignee;
ALTER TABLE conversations DROP COLUMN assigned_at, DROP COLUMN assignee_id;
