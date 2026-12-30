-- Spec 0069 part 1: WhatsApp calls in the panel. A call belongs to a conversation of a
-- WhatsApp inbox; its contact is the conversation's (a contact merge moves the conversation,
-- so the call follows it). call_rings is who it rang and who rejected it; the inbox and the
-- person each have their own call settings. RLS template of spec 0002 on every new table.

-- +goose Up
CREATE TABLE inbox_call_settings (
    tenant_id           uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    inbox_id            uuid        NOT NULL,
    enabled             boolean     NOT NULL DEFAULT false,
    missed_message      text        NULL CHECK (missed_message IS NULL OR char_length(missed_message) BETWEEN 1 AND 1000),
    use_inbox_hours     boolean     NOT NULL DEFAULT false,
    callback_permission boolean     NOT NULL DEFAULT false,
    permission_text     text        NULL CHECK (permission_text IS NULL OR char_length(permission_text) BETWEEN 1 AND 500),
    record              boolean     NOT NULL DEFAULT false,
    transcribe          boolean     NOT NULL DEFAULT false,
    version             integer     NOT NULL DEFAULT 1,
    updated_by          uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, inbox_id),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE
);
ALTER TABLE inbox_call_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE inbox_call_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inbox_call_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Whether a person takes calls; leaving the company removes it, like agent_availability.
CREATE TABLE agent_call_settings (
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id       uuid        NOT NULL,
    accepts_calls boolean     NOT NULL DEFAULT false,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
ALTER TABLE agent_call_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_call_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON agent_call_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE calls (
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    id               uuid        NOT NULL,
    inbox_id         uuid        NOT NULL,
    conversation_id  uuid        NOT NULL,
    provider         text        NOT NULL CHECK (provider IN ('whatsapp')),
    provider_call_id text        NOT NULL CHECK (char_length(provider_call_id) BETWEEN 1 AND 255),
    direction        text        NOT NULL CHECK (direction IN ('inbound', 'outbound')),
    status           text        NOT NULL DEFAULT 'ringing'
                                 CHECK (status IN ('ringing', 'in_progress', 'completed', 'missed', 'rejected', 'failed', 'no_answer')),
    end_reason       text        NULL CHECK (end_reason IN ('nobody_answered', 'nobody_available', 'rejected', 'outside_hours',
                                                            'calls_off', 'customer_rejected', 'agent_lost', 'provider_failed')),
    started_by       uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    accepted_by      uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    ringing_at       timestamptz NOT NULL,
    answered_at      timestamptz NULL,
    ended_at         timestamptz NULL,
    duration_seconds integer     NULL CHECK (duration_seconds BETWEEN 0 AND 86400),
    -- The offer of a ringing inbound call, kept only until it is answered or ends.
    sdp_offer        text        NULL CHECK (sdp_offer IS NULL OR char_length(sdp_offer) <= 32768),
    error_code       text        NULL CHECK (error_code IS NULL OR char_length(error_code) <= 64),
    created_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    CHECK ((status IN ('ringing', 'in_progress')) = (ended_at IS NULL))
);
CREATE UNIQUE INDEX calls_provider_id ON calls (tenant_id, inbox_id, provider_call_id);
-- A person is in one answered call at a time (spec 0069 §5).
CREATE UNIQUE INDEX calls_one_per_agent ON calls (tenant_id, accepted_by) WHERE status = 'in_progress';
CREATE INDEX calls_recent ON calls (tenant_id, created_at DESC, id DESC);
CREATE INDEX calls_by_conversation ON calls (tenant_id, conversation_id, created_at DESC);
-- The sweeps: calls that still ring or are in progress.
CREATE INDEX calls_live ON calls (tenant_id, ringing_at) WHERE status IN ('ringing', 'in_progress');
ALTER TABLE calls ENABLE ROW LEVEL SECURITY;
ALTER TABLE calls FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON calls
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE call_rings (
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    call_id     uuid        NOT NULL,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    rang_at     timestamptz NOT NULL,
    rejected_at timestamptz NULL,
    PRIMARY KEY (tenant_id, call_id, user_id),
    FOREIGN KEY (tenant_id, call_id) REFERENCES calls (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX call_rings_by_user ON call_rings (tenant_id, user_id) WHERE rejected_at IS NULL;
ALTER TABLE call_rings ENABLE ROW LEVEL SECURITY;
ALTER TABLE call_rings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON call_rings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE webhook_receipts DROP CONSTRAINT webhook_receipts_kind_check;
ALTER TABLE webhook_receipts ADD CONSTRAINT webhook_receipts_kind_check
    CHECK (kind IN ('message', 'status', 'echo', 'reaction', 'edit', 'call'));

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action',
                    'order_sent', 'order_paid', 'order_cancelled',
                    'call_started', 'call_ended'));

-- +goose Down
DELETE FROM conversation_events WHERE kind IN ('call_started', 'call_ended');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action',
                    'order_sent', 'order_paid', 'order_cancelled'));
DELETE FROM webhook_receipts WHERE kind = 'call';
ALTER TABLE webhook_receipts DROP CONSTRAINT webhook_receipts_kind_check;
ALTER TABLE webhook_receipts ADD CONSTRAINT webhook_receipts_kind_check
    CHECK (kind IN ('message', 'status', 'echo', 'reaction', 'edit'));
DROP TABLE call_rings;
DROP TABLE calls;
DROP TABLE agent_call_settings;
DROP TABLE inbox_call_settings;
