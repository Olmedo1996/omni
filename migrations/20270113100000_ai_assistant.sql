-- Spec 0048: the AI assistant that answers customers.
--
-- ai_assistants: one per company, what it is told and how far it goes. A conversation the
-- assistant attends carries assistant_since (NULL otherwise), how many replies it sent and
-- the last message of the customer it answered; the timeline records when it started, why
-- it handed over and who stopped it. Its messages are sent by 'assistant'.

-- +goose Up
CREATE TABLE ai_assistants (
    tenant_id       uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    enabled         boolean     NOT NULL DEFAULT false,
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    guidelines      text        NOT NULL DEFAULT '' CHECK (char_length(guidelines) <= 2000),
    guardrails      text        NOT NULL DEFAULT '' CHECK (char_length(guardrails) <= 2000),
    handoff_message text        NOT NULL CHECK (char_length(handoff_message) BETWEEN 1 AND 500),
    -- NULL: the model that suggests replies.
    model_id        uuid        NULL,
    max_replies     smallint    NOT NULL DEFAULT 5 CHECK (max_replies BETWEEN 1 AND 20),
    version         integer     NOT NULL DEFAULT 1,
    updated_by      uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at      timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, model_id) REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (model_id)
);
ALTER TABLE ai_assistants ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_assistants FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_assistants
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE conversations ADD COLUMN assistant_since timestamptz NULL;
ALTER TABLE conversations ADD COLUMN assistant_replies smallint NOT NULL DEFAULT 0 CHECK (assistant_replies >= 0);
ALTER TABLE conversations ADD COLUMN assistant_seq bigint NOT NULL DEFAULT 0 CHECK (assistant_seq >= 0);
-- Only a pending conversation without an owner is attended by the assistant.
ALTER TABLE conversations ADD CONSTRAINT conversations_assistant_check
    CHECK (assistant_since IS NULL OR (status = 'pending' AND assignee_id IS NULL));

ALTER TABLE messages DROP CONSTRAINT messages_sender_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_sender_type_check
    CHECK (sender_type IN ('contact', 'user', 'system', 'automation', 'assistant'));

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_actor_type_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_actor_type_check
    CHECK (actor_type IN ('contact', 'user', 'system', 'automation', 'assistant'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5',
                      'no_answer', 'asked_human', 'reply_limit', 'ai_unavailable', 'no_text',
                      'agent_replied', 'stopped'));

ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'test'));

-- +goose Down
DELETE FROM ai_usage WHERE feature = 'assistant';
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'test'));
DELETE FROM conversation_events WHERE kind IN ('assistant_started', 'assistant_handoff', 'assistant_stopped') OR actor_type = 'assistant';
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_actor_type_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_actor_type_check
    CHECK (actor_type IN ('contact', 'user', 'system', 'automation'));
DELETE FROM messages WHERE sender_type = 'assistant';
ALTER TABLE messages DROP CONSTRAINT messages_sender_type_check;
ALTER TABLE messages ADD CONSTRAINT messages_sender_type_check
    CHECK (sender_type IN ('contact', 'user', 'system', 'automation'));
ALTER TABLE conversations DROP CONSTRAINT conversations_assistant_check;
ALTER TABLE conversations DROP COLUMN assistant_seq;
ALTER TABLE conversations DROP COLUMN assistant_replies;
ALTER TABLE conversations DROP COLUMN assistant_since;
DROP TABLE ai_assistants;
