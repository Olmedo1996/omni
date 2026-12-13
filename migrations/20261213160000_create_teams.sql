-- Spec 0019: teams (module teams), their members, and the team a conversation is handed to.
-- A team organises work inside the inboxes a person already sees: it grants no access.
-- RLS template of spec 0002 on both new tables.

-- +goose Up
CREATE TABLE teams (
    id          uuid        PRIMARY KEY,           -- UUIDv7 generated in Go (ADR-0018)
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60 AND name = btrim(name)),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 200),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)                         -- target of composite foreign keys
);
-- One name per company, whatever the capitalisation: two concurrent creates of "Billing" and
-- "billing" end with one team and one 409.
CREATE UNIQUE INDEX teams_name ON teams (tenant_id, lower(name));

CREATE TABLE team_members (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    team_id    uuid        NOT NULL,
    user_id    uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id),
    FOREIGN KEY (tenant_id, team_id) REFERENCES teams (tenant_id, id) ON DELETE CASCADE,
    -- Crosses modules in the database only, like inbox_members: leaving the company removes
    -- the person from every team in the same statement, and a person of another company can
    -- never be added.
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
CREATE INDEX team_members_by_user ON team_members (tenant_id, user_id);

-- Deleting a team leaves its conversations without a team; owner and history stay.
ALTER TABLE conversations
    ADD COLUMN team_id uuid NULL,
    ADD CONSTRAINT conversations_team_fk FOREIGN KEY (tenant_id, team_id)
        REFERENCES teams (tenant_id, id) ON DELETE SET NULL (team_id);
-- The queue of a team: its conversations, newest activity first.
CREATE INDEX conversations_team ON conversations (tenant_id, team_id, status, last_activity_at DESC, id DESC)
  WHERE team_id IS NOT NULL;

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed'));

ALTER TABLE teams ENABLE ROW LEVEL SECURITY;
ALTER TABLE teams FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON teams
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE team_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE team_members FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON team_members
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DELETE FROM conversation_events WHERE kind = 'team_changed';
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned'));
DROP INDEX conversations_team;
ALTER TABLE conversations DROP CONSTRAINT conversations_team_fk, DROP COLUMN team_id;
DROP TABLE team_members;
DROP TABLE teams;
