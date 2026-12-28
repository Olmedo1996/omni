-- +goose Up
-- Spec 0064: what the AI remembers of a contact. A memory is a short fact the AI saved when
-- a conversation was resolved, or that a person wrote; the assistant and the copilot read
-- them. A person's memory (source 'person') is never changed by the AI.

CREATE TABLE contact_memories (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    contact_id      uuid        NOT NULL,
    text            text        NOT NULL CHECK (char_length(text) BETWEEN 1 AND 300),
    source          text        NOT NULL CHECK (source IN ('ai', 'person')),
    -- The person who wrote or last edited it; NULL for the AI's own.
    updated_by      uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    -- The conversation the AI learned it from, while it exists.
    conversation_id uuid        NULL,
    version         integer     NOT NULL DEFAULT 1,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE SET NULL (conversation_id)
);
CREATE INDEX contact_memories_by_contact ON contact_memories (tenant_id, contact_id, created_at, id);
ALTER TABLE contact_memories ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_memories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_memories
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- What the assistant learns from ('none', the conversations it attended, or all), what not
-- to remember besides omni's own rule, and which contact attributes it reads.
ALTER TABLE ai_assistants
    ADD COLUMN memory_source      text   NOT NULL DEFAULT 'none' CHECK (memory_source IN ('none', 'assistant', 'all')),
    ADD COLUMN memory_avoid       text   NOT NULL DEFAULT '' CHECK (char_length(memory_avoid) <= 1000),
    ADD COLUMN contact_attributes text[] NOT NULL DEFAULT '{}' CHECK (cardinality(contact_attributes) <= 20);

ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'transcription', 'vision', 'tone', 'memory', 'test'));

-- +goose Down
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
DELETE FROM ai_usage WHERE feature = 'memory';
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'transcription', 'vision', 'tone', 'test'));
ALTER TABLE ai_assistants DROP COLUMN contact_attributes, DROP COLUMN memory_avoid, DROP COLUMN memory_source;
DROP TABLE contact_memories;
