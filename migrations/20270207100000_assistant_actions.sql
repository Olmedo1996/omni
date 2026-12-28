-- Spec 0064 PR2: the actions the AI assistant may take in a conversation (labels, priority,
-- contact details, conversation attributes, teams, resolving and a note for the team), and
-- the timeline event of an action it could not take.

-- +goose Up
ALTER TABLE ai_assistants
    ADD COLUMN actions jsonb NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(actions) = 'object' AND pg_column_size(actions) <= 16384);

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5',
                      'no_answer', 'asked_human', 'reply_limit', 'ai_unavailable', 'no_text',
                      'agent_replied', 'stopped',
                      'completed', 'handoff', 'assistant', 'failed', 'loop', 'closed', 'assigned',
                      'team', 'resolved_by_customer', 'refused'));

-- +goose Down
DELETE FROM conversation_events WHERE kind = 'assistant_action' OR reason IN ('team', 'resolved_by_customer', 'refused');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5',
                      'no_answer', 'asked_human', 'reply_limit', 'ai_unavailable', 'no_text',
                      'agent_replied', 'stopped',
                      'completed', 'handoff', 'assistant', 'failed', 'loop', 'closed', 'assigned'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended'));
ALTER TABLE ai_assistants DROP COLUMN actions;
