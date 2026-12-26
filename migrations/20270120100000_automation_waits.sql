-- Spec 0052, second part: rules that wait. Two events, no_team_reply and no_customer_reply,
-- carry a wait in minutes (10 to 43 200). A message arms one wait per rule, conversation and
-- episode; a job fires the due ones and evaluates the rule then, if the episode still holds.

-- +goose Up
ALTER TABLE automation_rules ADD COLUMN wait_minutes integer NULL;
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened', 'sla_missed', 'csat_received',
                     'no_team_reply', 'no_customer_reply'));
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_wait_check
    CHECK ((event IN ('no_team_reply', 'no_customer_reply')) = (wait_minutes IS NOT NULL)
           AND (wait_minutes IS NULL OR wait_minutes BETWEEN 10 AND 43200));

-- One row per rule, conversation and episode (§6). episode_seq is the position of the message
-- that started the episode. executing is never taken again: a job that died there leaves it.
CREATE TABLE automation_waits (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    rule_id         uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    kind            text        NOT NULL CHECK (kind IN ('no_team_reply', 'no_customer_reply')),
    episode_seq     bigint      NOT NULL CHECK (episode_seq > 0),
    due_at          timestamptz NOT NULL,
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executing', 'executed', 'skipped')),
    skip_reason     text        NULL CHECK (skip_reason IN ('episode_moved', 'resolved', 'expired', 'rule_changed')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, rule_id, conversation_id, episode_seq),
    FOREIGN KEY (tenant_id, rule_id) REFERENCES automation_rules (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX automation_waits_due ON automation_waits (tenant_id, due_at) WHERE status = 'pending';
CREATE INDEX automation_waits_conversation ON automation_waits (tenant_id, conversation_id);
CREATE INDEX automation_waits_rule ON automation_waits (tenant_id, rule_id) WHERE status = 'pending';
CREATE INDEX automation_waits_old ON automation_waits (updated_at) WHERE status IN ('executed', 'skipped');

ALTER TABLE automation_waits ENABLE ROW LEVEL SECURITY;
ALTER TABLE automation_waits FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON automation_waits
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE automation_waits;
DELETE FROM automation_rules WHERE event IN ('no_team_reply', 'no_customer_reply');
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_wait_check;
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened', 'sla_missed', 'csat_received'));
ALTER TABLE automation_rules DROP COLUMN wait_minutes;
