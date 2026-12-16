-- Spec 0027: automatic assignment. The availability and presence of each person (module
-- assignments), the switches of inboxes, their members and teams, and the waiting queue of
-- conversations. The choice is counted live in PostgreSQL: there is no load counter that
-- could drift (spec 0027 §6). RLS template of spec 0002 on the new table.

-- +goose Up
CREATE TABLE agent_availability (
    tenant_id             uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id               uuid        NOT NULL,
    status                text        NOT NULL DEFAULT 'online' CHECK (status IN ('online', 'busy', 'offline')),
    last_seen_at          timestamptz NULL,      -- last heartbeat of an open app (presence)
    last_auto_assigned_at timestamptz NULL,      -- tie-break of the choice: longest ago first
    updated_at            timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id),
    -- Crosses modules in the database only, like inbox_members: leaving the company removes it.
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);

ALTER TABLE agent_availability ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_availability FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON agent_availability
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Existing inboxes stay off; the API creates new ones on (spec 0027 §13).
ALTER TABLE inboxes
    ADD COLUMN auto_assign boolean NOT NULL DEFAULT false,
    ADD COLUMN auto_assign_max_per_agent smallint NULL CHECK (auto_assign_max_per_agent BETWEEN 1 AND 100);
ALTER TABLE inbox_members ADD COLUMN auto_assign boolean NOT NULL DEFAULT true;
ALTER TABLE teams ADD COLUMN auto_assign boolean NOT NULL DEFAULT true;

-- waiting_since: when it was left without an owner (the queue order); waiting_reason: why
-- the last run could not assign it.
ALTER TABLE conversations
    ADD COLUMN waiting_since timestamptz NULL,
    ADD COLUMN waiting_reason text NULL CHECK (waiting_reason IN ('nobody_online', 'all_at_limit', 'team_disabled', 'too_old', 'only_previous_owner'));
UPDATE conversations SET waiting_since = last_activity_at WHERE assignee_id IS NULL AND status = 'open';
-- The queue of an inbox: priority first, then who waits longest.
CREATE INDEX conversations_waiting ON conversations (tenant_id, inbox_id,
    (CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END),
    waiting_since)
  WHERE assignee_id IS NULL AND status = 'open';

-- When the owner loses the company, the foreign key sets assignee_id to NULL; this keeps the
-- row valid (assigned_at goes with it) and puts the conversation in the queue.
-- +goose StatementBegin
CREATE FUNCTION conversations_owner_cleared() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.assignee_id IS NULL AND OLD.assignee_id IS NOT NULL THEN
        NEW.assigned_at := NULL;
        NEW.waiting_since := COALESCE(NEW.waiting_since, now());
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER conversations_owner_cleared BEFORE UPDATE OF assignee_id ON conversations
    FOR EACH ROW EXECUTE FUNCTION conversations_owner_cleared();

-- The timeline explains automatic assignment: the reason of a return to the queue, and how
-- many active conversations the person had when one was given to them.
ALTER TABLE conversation_events
    ADD COLUMN reason text NULL CHECK (reason IN ('owner_unavailable', 'access_lost')),
    ADD COLUMN active_count integer NULL CHECK (active_count >= 0);
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue'));

-- +goose Down
DELETE FROM conversation_events WHERE kind IN ('auto_assigned', 'returned_to_queue');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed', 'macro_applied'));
ALTER TABLE conversation_events DROP COLUMN active_count, DROP COLUMN reason;
DROP TRIGGER conversations_owner_cleared ON conversations;
DROP FUNCTION conversations_owner_cleared();
DROP INDEX conversations_waiting;
ALTER TABLE conversations DROP COLUMN waiting_reason, DROP COLUMN waiting_since;
ALTER TABLE teams DROP COLUMN auto_assign;
ALTER TABLE inbox_members DROP COLUMN auto_assign;
ALTER TABLE inboxes DROP COLUMN auto_assign_max_per_agent, DROP COLUMN auto_assign;
DROP TABLE agent_availability;
