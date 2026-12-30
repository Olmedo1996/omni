-- Spec 0069 part 2: the business calls the customer. A call the agent starts keeps the answer
-- of the customer's phone until it is answered, so the agent's browser can read it; the agent
-- has one such call ringing at a time. The customer's permission to be called is kept per
-- contact and inbox (Meta decides; omni keeps the last state to show it and not to ask twice).

-- +goose Up
ALTER TABLE calls ADD COLUMN sdp_answer text NULL CHECK (sdp_answer IS NULL OR char_length(sdp_answer) <= 32768);
ALTER TABLE calls DROP CONSTRAINT calls_end_reason_check;
ALTER TABLE calls ADD CONSTRAINT calls_end_reason_check
    CHECK (end_reason IN ('nobody_answered', 'nobody_available', 'rejected', 'outside_hours', 'calls_off',
                          'customer_rejected', 'agent_lost', 'provider_failed', 'cancelled'));
-- A person calls one customer at a time (spec 0069 §5).
CREATE UNIQUE INDEX calls_one_outbound_per_agent ON calls (tenant_id, started_by)
    WHERE status = 'ringing' AND direction = 'outbound';

CREATE TABLE contact_call_permissions (
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    inbox_id     uuid        NOT NULL,
    contact_id   uuid        NOT NULL,
    status       text        NOT NULL CHECK (status IN ('none', 'requested', 'temporary', 'permanent', 'rejected')),
    expires_at   timestamptz NULL,
    requested_at timestamptz NULL,
    requested_by uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, inbox_id, contact_id),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE
);
ALTER TABLE contact_call_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_call_permissions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_call_permissions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action',
                    'order_sent', 'order_paid', 'order_cancelled',
                    'call_started', 'call_ended', 'call_permission'));

-- +goose Down
DELETE FROM conversation_events WHERE kind = 'call_permission';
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
DROP TABLE contact_call_permissions;
DROP INDEX calls_one_outbound_per_agent;
UPDATE calls SET end_reason = NULL WHERE end_reason = 'cancelled';
ALTER TABLE calls DROP CONSTRAINT calls_end_reason_check;
ALTER TABLE calls ADD CONSTRAINT calls_end_reason_check
    CHECK (end_reason IN ('nobody_answered', 'nobody_available', 'rejected', 'outside_hours', 'calls_off',
                          'customer_rejected', 'agent_lost', 'provider_failed'));
ALTER TABLE calls DROP COLUMN sdp_answer;
