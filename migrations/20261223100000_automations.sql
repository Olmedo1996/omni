-- Spec 0031: automation rules of a company, the record of what each one did, and the business
-- hours, greeting and out-of-office message of each inbox. What a rule does in a conversation
-- is done through the same use cases a person uses, with the rule as the actor: timeline
-- events and messages name it (actor_type / sender_type 'automation', with its name in
-- actor_label so everybody can read the line). A conversation can be snoozed until a time.

-- +goose Up
CREATE TABLE automation_rules (
    id               uuid        PRIMARY KEY,
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name             citext      NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description      text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    event            text        NOT NULL CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                                                           'conversation_resolved', 'conversation_reopened')),
    conditions       jsonb       NOT NULL,
    actions          jsonb       NOT NULL,
    position         integer     NOT NULL CHECK (position >= 0),
    stop_after_match boolean     NOT NULL DEFAULT false,
    active           boolean     NOT NULL DEFAULT false,
    version          integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_by       uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_by       uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, name)
);
-- The rules of an event, in their order: what the evaluation reads for every event.
CREATE INDEX automation_rules_event ON automation_rules (tenant_id, event, position) WHERE active;
CREATE INDEX automation_rules_order ON automation_rules (tenant_id, position, id);

-- One row per rule and event (§6): the claim that makes a retried job do nothing, and the
-- history of the rule (§9). rule_id has no foreign key: the record of a deleted rule stays,
-- with its name and the version that acted, until the retention sweep.
CREATE TABLE automation_runs (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    rule_id         uuid        NOT NULL,
    rule_name       text        NOT NULL,
    rule_version    integer     NOT NULL,
    rule_snapshot   jsonb       NOT NULL,
    event_id        uuid        NOT NULL,
    event           text        NOT NULL,
    conversation_id uuid        NOT NULL,
    depth           smallint    NOT NULL CHECK (depth >= 0),
    outcome         text        NOT NULL CHECK (outcome IN ('acted', 'no_match', 'skipped_loop', 'skipped_depth', 'skipped_rate')),
    details         jsonb       NOT NULL DEFAULT '[]',
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, rule_id, event_id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX automation_runs_rule ON automation_runs (tenant_id, rule_id, created_at DESC, id DESC);
-- The limit of runs per rule, conversation and hour (§5.4).
CREATE INDEX automation_runs_rate ON automation_runs (tenant_id, rule_id, conversation_id, created_at) WHERE outcome = 'acted';
CREATE INDEX automation_runs_old ON automation_runs (created_at);

-- The business hours and automatic replies of an inbox (§5.7). hours holds the seven days,
-- Sunday first; no row, or empty hours, is always open.
CREATE TABLE inbox_auto_replies (
    tenant_id             uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    inbox_id              uuid        NOT NULL,
    time_zone             text        NULL,  -- NULL: the company's
    hours                 jsonb       NOT NULL DEFAULT '[]',
    greeting_message      text        NULL CHECK (char_length(greeting_message) BETWEEN 1 AND 1000),
    out_of_office_message text        NULL CHECK (char_length(out_of_office_message) BETWEEN 1 AND 1000),
    version               integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
    updated_by            uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at            timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, inbox_id),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE
);

-- One greeting per conversation (day is the day it was sent, kept for the record) and one
-- out-of-office message per conversation and day of the inbox (§6).
CREATE TABLE auto_reply_sends (
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    kind            text        NOT NULL CHECK (kind IN ('greeting', 'out_of_office')),
    day             date        NOT NULL,
    message_id      uuid        NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX auto_reply_sends_greeting ON auto_reply_sends (conversation_id) WHERE kind = 'greeting';
CREATE UNIQUE INDEX auto_reply_sends_out_of_office ON auto_reply_sends (conversation_id, day) WHERE kind = 'out_of_office';

-- A rule is an actor of the timeline and of messages.
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_actor_type_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_actor_type_check
    CHECK (actor_type IN ('contact', 'user', 'system', 'automation'));
ALTER TABLE conversation_events ADD COLUMN actor_label text NULL CHECK (char_length(actor_label) <= 80);
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied'));
ALTER TABLE messages DROP CONSTRAINT messages_sender_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_sender_type_check
    CHECK (sender_type IN ('contact', 'user', 'system', 'automation'));
ALTER TABLE messages ADD COLUMN sender_label text NULL CHECK (char_length(sender_label) <= 80);

-- Snoozed until a time (§5.3); a sweep opens the conversation again when it comes.
ALTER TABLE conversations ADD COLUMN snoozed_until timestamptz NULL;
CREATE INDEX conversations_snoozed ON conversations (snoozed_until) WHERE status = 'snoozed';

ALTER TABLE automation_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE automation_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON automation_rules
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE automation_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE automation_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON automation_runs
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE inbox_auto_replies ENABLE ROW LEVEL SECURITY;
ALTER TABLE inbox_auto_replies FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inbox_auto_replies
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE auto_reply_sends ENABLE ROW LEVEL SECURITY;
ALTER TABLE auto_reply_sends FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON auto_reply_sends
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP INDEX conversations_snoozed;
ALTER TABLE conversations DROP COLUMN snoozed_until;
DELETE FROM messages WHERE sender_type = 'automation';
ALTER TABLE messages DROP COLUMN sender_label;
ALTER TABLE messages DROP CONSTRAINT messages_sender_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_sender_type_check CHECK (sender_type IN ('contact', 'user', 'system'));
DELETE FROM conversation_events WHERE actor_type = 'automation' OR kind IN ('snoozed', 'automation_applied');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue'));
ALTER TABLE conversation_events DROP COLUMN actor_label;
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_actor_type_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_actor_type_check
    CHECK (actor_type IN ('contact', 'user', 'system'));
DROP TABLE auto_reply_sends;
DROP TABLE inbox_auto_replies;
DROP TABLE automation_runs;
DROP TABLE automation_rules;
