-- Spec 0054, second part: what the AI reads from images, and readings in the search.
--
-- ai_models.vision: a chat model that also takes images (spec 0054 §8). Only such a model can
--   read images; its price stays per million tokens.
-- ai_settings.vision_model_id: the model that reads images; auto_read_images turns on the
--   reading of the images the customer sends.
-- ai_readings_search: the messages search (spec 0032) also finds a conversation by what was
--   said in an audio or written in an image, with the same expression as the other indexes.

-- +goose Up
ALTER TABLE ai_models ADD COLUMN vision boolean NOT NULL DEFAULT false;
ALTER TABLE ai_models ADD CONSTRAINT ai_models_vision_chat CHECK (NOT vision OR purpose = 'chat');

ALTER TABLE ai_settings ADD COLUMN vision_model_id uuid NULL;
ALTER TABLE ai_settings ADD FOREIGN KEY (tenant_id, vision_model_id)
    REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (vision_model_id);
ALTER TABLE ai_settings ADD COLUMN auto_read_images boolean NOT NULL DEFAULT false;

ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'transcription', 'vision', 'test'));

CREATE INDEX ai_readings_search ON ai_readings USING gin (tenant_id, omni_search_vector(text))
    WHERE status = 'done';

-- +goose Down
DROP INDEX ai_readings_search;
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_feature_check;
DELETE FROM ai_usage WHERE feature = 'vision';
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_feature_check
    CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'copilot', 'assistant', 'transcription', 'test'));
ALTER TABLE ai_settings DROP COLUMN auto_read_images;
ALTER TABLE ai_settings DROP COLUMN vision_model_id;
ALTER TABLE ai_models DROP CONSTRAINT ai_models_vision_chat;
ALTER TABLE ai_models DROP COLUMN vision;
