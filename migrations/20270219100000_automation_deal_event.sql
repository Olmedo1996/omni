-- Spec 0077: rules can hear a deal of the conversation moving to another stage.

-- +goose Up
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened', 'sla_missed', 'csat_received',
                     'tone_changed', 'deal_stage_changed', 'no_team_reply', 'no_customer_reply'));

-- +goose Down
DELETE FROM automation_rules WHERE event = 'deal_stage_changed';
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened', 'sla_missed', 'csat_received',
                     'tone_changed', 'no_team_reply', 'no_customer_reply'));
