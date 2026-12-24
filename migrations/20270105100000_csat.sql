-- Spec 0042: satisfaction surveys (CSAT).
--
-- inbox_csat_settings: whether an inbox sends a survey when a conversation is resolved, its
--   text, how many days the customer has to answer, and an optional rule on the tags.
-- csat_surveys: one survey per conversation and cycle (§6), with the team, inbox and assignee
--   of the resolution (§5.3) and the hash of its link's token (§5.6).
-- csat_responses: the rating (1 to 5) and comment of a survey; changed while it is open.
-- conversation_events: csat_sent, csat_not_sent and csat_received lines; automation rules can
--   react to csat_received (§7).

-- +goose Up
CREATE TABLE inbox_csat_settings (
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    inbox_id    uuid        NOT NULL,
    enabled     boolean     NOT NULL DEFAULT false,
    message     text        NOT NULL DEFAULT '' CHECK (char_length(message) <= 500),
    window_days integer     NOT NULL DEFAULT 7 CHECK (window_days BETWEEN 1 AND 90),
    tag_rule    text        NOT NULL DEFAULT 'none' CHECK (tag_rule IN ('none', 'any', 'none_of')),
    tags        text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(tags) <= 20),
    version     integer     NOT NULL DEFAULT 1,
    updated_by  uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at  timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, inbox_id),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX inbox_csat_settings_enabled ON inbox_csat_settings (tenant_id) WHERE enabled;

CREATE TABLE csat_surveys (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    -- The cycle of the conversation (spec 0033 §5.1) the survey closes.
    cycle_started_at timestamptz NOT NULL,
    inbox_id        uuid        NOT NULL,
    team_id         uuid        NULL,
    assignee_id     uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    message_id      uuid        NULL,
    token_hash      bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    sent_at         timestamptz NOT NULL,
    expires_at      timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT csat_surveys_cycle UNIQUE (tenant_id, conversation_id, cycle_started_at),
    UNIQUE (tenant_id, id)
);
CREATE INDEX csat_surveys_conversation ON csat_surveys (tenant_id, conversation_id, sent_at);
CREATE INDEX csat_surveys_sent ON csat_surveys (tenant_id, sent_at);

CREATE TABLE csat_responses (
    survey_id  uuid        PRIMARY KEY,
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    rating     smallint    NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment    text        NOT NULL DEFAULT '' CHECK (char_length(comment) <= 1000),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, survey_id) REFERENCES csat_surveys (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX csat_responses_created ON csat_responses (tenant_id, created_at);

ALTER TABLE inbox_csat_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE inbox_csat_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inbox_csat_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE csat_surveys ENABLE ROW LEVEL SECURITY;
ALTER TABLE csat_surveys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON csat_surveys
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE csat_responses ENABLE ROW LEVEL SECURITY;
ALTER TABLE csat_responses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON csat_responses
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- csat_sent and csat_not_sent name the survey in target_id; csat_not_sent says why in
-- reason; csat_received carries the rating in reason ('1' to '5').
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received'));

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5'));

ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened', 'sla_missed', 'csat_received'));

-- +goose Down
DELETE FROM automation_rules WHERE event = 'csat_received';
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened', 'sla_missed'));
DELETE FROM conversation_events WHERE kind IN ('csat_sent', 'csat_not_sent', 'csat_received');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed'));
DROP TABLE csat_responses;
DROP TABLE csat_surveys;
DROP TABLE inbox_csat_settings;
