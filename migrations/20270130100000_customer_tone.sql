-- Spec 0058: the AI reads the customer's tone and may raise the priority.
--
-- conversations.tone: the last tone read (none until read); tone_urgent says the customer has
--   an urgency; tone_reason is one line on why, about the customer, never logged; tone_seq is
--   the last message of the contact that was read, so two readings that cross never go back;
--   tone_raised_to is the highest priority the AI asked for, so it never raises again what a
--   person lowered unless the tone gets worse.
-- conversation_events: tone_priority_raised, by the system, with fields {from, to}.
-- ai_settings: the model of the tone, and the two switches (off by default).

-- +goose Up
ALTER TABLE conversations
    ADD COLUMN tone text NOT NULL DEFAULT 'none' CHECK (tone IN ('none', 'positive', 'neutral', 'negative')),
    ADD COLUMN tone_urgent boolean NOT NULL DEFAULT false,
    ADD COLUMN tone_reason text NULL CHECK (char_length(tone_reason) <= 280),
    ADD COLUMN tone_seq bigint NOT NULL DEFAULT 0,
    ADD COLUMN tone_at timestamptz NULL,
    ADD COLUMN tone_raised_to text NULL CHECK (tone_raised_to IN ('high', 'urgent'));

CREATE INDEX conversations_upset ON conversations (tenant_id, last_activity_at DESC)
    WHERE tone = 'negative' OR tone_urgent;

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised'));

ALTER TABLE ai_settings ADD COLUMN tone_model_id uuid NULL;
ALTER TABLE ai_settings ADD FOREIGN KEY (tenant_id, tone_model_id)
    REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (tone_model_id);
ALTER TABLE ai_settings ADD COLUMN auto_tone boolean NOT NULL DEFAULT false;
ALTER TABLE ai_settings ADD COLUMN tone_raises_priority boolean NOT NULL DEFAULT false;

ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'transcription', 'vision', 'tone', 'test'));

-- +goose Down
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
DELETE FROM ai_usage WHERE feature = 'tone';
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'transcription', 'vision', 'test'));
ALTER TABLE ai_settings DROP COLUMN tone_raises_priority;
ALTER TABLE ai_settings DROP COLUMN auto_tone;
ALTER TABLE ai_settings DROP COLUMN tone_model_id;
DELETE FROM conversation_events WHERE kind = 'tone_priority_raised';
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped'));
DROP INDEX conversations_upset;
ALTER TABLE conversations DROP COLUMN tone_raised_to, DROP COLUMN tone_at, DROP COLUMN tone_seq,
    DROP COLUMN tone_reason, DROP COLUMN tone_urgent, DROP COLUMN tone;
