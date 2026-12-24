-- Spec 0041 (part 2): the copilot of a conversation and FAQs made from a conversation.
--
-- ai_settings.copilot_model_id: the model of the copilot; without one, the copilot uses the
--   model of suggested replies.
-- copilot_turns: what a person asked the copilot about a conversation and what it answered,
--   with the sources of the knowledge base it used. Each person sees only their own; the
--   newest 20 of a person and conversation are kept, for 30 days.

-- +goose Up
ALTER TABLE ai_settings ADD COLUMN copilot_model_id uuid NULL;
ALTER TABLE ai_settings ADD FOREIGN KEY (tenant_id, copilot_model_id)
    REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (copilot_model_id);

ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'test'));

ALTER TABLE ai_prompts DROP CONSTRAINT ai_prompts_key_check;
ALTER TABLE ai_prompts ADD CONSTRAINT ai_prompts_key_check
    CHECK (key IN ('improve', 'fix', 'friendly', 'formal', 'shorter', 'reply', 'summary', 'classify', 'copilot', 'faq'));

CREATE TABLE copilot_turns (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role            text        NOT NULL CHECK (role IN ('user', 'assistant')),
    content         text        NOT NULL CHECK (char_length(content) BETWEEN 1 AND 20000),
    -- The sources of an answer: [{"id","kind","title","url"}], never their text.
    sources         jsonb       NOT NULL DEFAULT '[]'::jsonb,
    -- The request a question and its answer came from: a retry of the request finds them.
    request_key     text        NOT NULL CHECK (char_length(request_key) BETWEEN 1 AND 120),
    created_at      timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT copilot_turns_request UNIQUE (tenant_id, request_key, role)
);
CREATE INDEX copilot_turns_chat ON copilot_turns (tenant_id, conversation_id, user_id, created_at);
CREATE INDEX copilot_turns_age ON copilot_turns (tenant_id, created_at);

ALTER TABLE copilot_turns ENABLE ROW LEVEL SECURITY;
ALTER TABLE copilot_turns FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON copilot_turns
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE copilot_turns;
DELETE FROM ai_prompts WHERE key IN ('copilot', 'faq');
ALTER TABLE ai_prompts DROP CONSTRAINT ai_prompts_key_check;
ALTER TABLE ai_prompts ADD CONSTRAINT ai_prompts_key_check
    CHECK (key IN ('improve', 'fix', 'friendly', 'formal', 'shorter', 'reply', 'summary', 'classify'));
DELETE FROM ai_usage WHERE feature = 'copilot';
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'test'));
ALTER TABLE ai_settings DROP COLUMN copilot_model_id;
