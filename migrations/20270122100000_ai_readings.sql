-- Spec 0054: audio transcription with the AI of the company.
--
-- ai_models.purpose 'audio': a model of /audio/transcriptions, priced per minute of audio
--   (price_per_minute, USD). Chat and embedding models keep their price per million tokens.
-- ai_settings.transcription_model_id: the model of the transcriptions; auto_transcribe turns on
--   the transcription of the audios the customer sends.
-- ai_usage.audio_seconds: what a transcription took, for its cost and the usage screen.
-- ai_readings: what the AI read from one file (its transcription), one row per file and kind,
--   with where it stands. The text is customer content: it never goes to a log.

-- +goose Up
ALTER TABLE ai_models DROP CONSTRAINT ai_models_purpose_check;
ALTER TABLE ai_models ADD CONSTRAINT ai_models_purpose_check CHECK (purpose IN ('chat', 'embedding', 'audio'));
ALTER TABLE ai_models ADD COLUMN price_per_minute numeric(12,6) NOT NULL DEFAULT 0 CHECK (price_per_minute >= 0);

ALTER TABLE ai_settings ADD COLUMN transcription_model_id uuid NULL;
ALTER TABLE ai_settings ADD FOREIGN KEY (tenant_id, transcription_model_id)
    REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (transcription_model_id);
ALTER TABLE ai_settings ADD COLUMN auto_transcribe boolean NOT NULL DEFAULT false;

ALTER TABLE ai_usage ADD COLUMN audio_seconds integer NOT NULL DEFAULT 0 CHECK (audio_seconds >= 0);
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'transcription', 'test'));

CREATE TABLE ai_readings (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    attachment_id   uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    kind            text        NOT NULL CHECK (kind IN ('transcript', 'image')),
    status          text        NOT NULL CHECK (status IN ('pending', 'running', 'done', 'failed', 'skipped')),
    reason          text        NULL CHECK (char_length(reason) <= 40),
    text            text        NOT NULL DEFAULT '' CHECK (char_length(text) <= 8000),
    language        text        NOT NULL DEFAULT '' CHECK (char_length(language) <= 20),
    seconds         integer     NOT NULL DEFAULT 0 CHECK (seconds >= 0),
    model_id        uuid        NULL,
    attempt         smallint    NOT NULL DEFAULT 0 CHECK (attempt >= 0),
    -- Who asked: a person's button, or nobody for the automatic transcription.
    requested_by    uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    UNIQUE (tenant_id, id),
    CONSTRAINT ai_readings_one UNIQUE (tenant_id, attachment_id, kind),
    CONSTRAINT ai_readings_reason CHECK ((status IN ('failed', 'skipped')) = (reason IS NOT NULL)),
    FOREIGN KEY (tenant_id, attachment_id) REFERENCES attachments (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX ai_readings_conversation ON ai_readings (tenant_id, conversation_id);

ALTER TABLE ai_readings ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_readings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_readings
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE ai_readings;
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
DELETE FROM ai_usage WHERE feature = 'transcription';
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'test'));
ALTER TABLE ai_usage DROP COLUMN audio_seconds;
ALTER TABLE ai_settings DROP COLUMN auto_transcribe;
ALTER TABLE ai_settings DROP COLUMN transcription_model_id;
DELETE FROM ai_models WHERE purpose = 'audio';
ALTER TABLE ai_models DROP COLUMN price_per_minute;
ALTER TABLE ai_models DROP CONSTRAINT ai_models_purpose_check;
ALTER TABLE ai_models ADD CONSTRAINT ai_models_purpose_check CHECK (purpose IN ('chat', 'embedding'));
