-- Spec 0040: the AI foundation of a company.
--
-- ai_providers: where a company's AI runs, with its API key sealed by the credentials keyring
--   (credcrypt, ADR-0040). The key never leaves the server; only its last four characters do.
-- ai_models: the models a company uses, each of one of its providers, with its price in USD per
--   million tokens. A model without a price counts as costing nothing.
-- ai_settings: one row per company: which model each feature uses, the monthly budget and the
--   daily cap per person.
-- ai_prompts: the prompts a company changed; the others come from the code.
-- ai_usage: one row per call, with its tokens and cost. Never the prompt or the answer.

-- +goose Up
CREATE TABLE ai_providers (
    id             uuid        PRIMARY KEY,
    tenant_id      uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    kind           text        NOT NULL CHECK (kind IN ('openai', 'deepseek', 'anthropic', 'gemini', 'groq', 'mistral',
                                                        'openrouter', 'ollama', 'openai_compatible')),
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    base_url       text        NOT NULL DEFAULT '' CHECK (char_length(base_url) <= 300),
    key_ciphertext bytea       NULL,
    key_key_id     smallint    NULL,
    key_last4      text        NOT NULL DEFAULT '' CHECK (char_length(key_last4) <= 4),
    -- The last failure, as a code (invalid_key, quota, ...): never the provider's message.
    last_error     text        NULL CHECK (char_length(last_error) <= 32),
    last_error_at  timestamptz NULL,
    last_ok_at     timestamptz NULL,
    version        integer     NOT NULL DEFAULT 1,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL,
    UNIQUE (tenant_id, id),
    CONSTRAINT ai_providers_name UNIQUE (tenant_id, name),
    CHECK ((key_ciphertext IS NULL) = (key_key_id IS NULL))
);

CREATE TABLE ai_models (
    id                    uuid          PRIMARY KEY,
    tenant_id             uuid          NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    provider_id           uuid          NOT NULL,
    model                 text          NOT NULL CHECK (char_length(model) BETWEEN 1 AND 120),
    purpose               text          NOT NULL CHECK (purpose IN ('chat', 'embedding')),
    input_price_per_mtok  numeric(12,6) NOT NULL DEFAULT 0 CHECK (input_price_per_mtok >= 0),
    output_price_per_mtok numeric(12,6) NOT NULL DEFAULT 0 CHECK (output_price_per_mtok >= 0),
    version               integer       NOT NULL DEFAULT 1,
    created_at            timestamptz   NOT NULL,
    updated_at            timestamptz   NOT NULL,
    UNIQUE (tenant_id, id),
    CONSTRAINT ai_models_unique UNIQUE (tenant_id, provider_id, model, purpose),
    FOREIGN KEY (tenant_id, provider_id) REFERENCES ai_providers (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE ai_settings (
    tenant_id            uuid          PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    enabled              boolean       NOT NULL DEFAULT true,
    rewrite_model_id     uuid          NULL,
    summary_model_id     uuid          NULL,
    reply_model_id       uuid          NULL,
    classify_model_id    uuid          NULL,
    embedding_model_id   uuid          NULL,
    monthly_budget_usd   numeric(12,2) NULL CHECK (monthly_budget_usd >= 0),
    daily_calls_per_user integer       NOT NULL DEFAULT 200 CHECK (daily_calls_per_user BETWEEN 0 AND 100000),
    -- The months whose 80 % and 100 % warnings were sent, as YYYY-MM: one each per month.
    warned_80_month      text          NULL,
    warned_100_month     text          NULL,
    version              integer       NOT NULL DEFAULT 1,
    updated_at           timestamptz   NOT NULL,
    FOREIGN KEY (tenant_id, rewrite_model_id) REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (rewrite_model_id),
    FOREIGN KEY (tenant_id, summary_model_id) REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (summary_model_id),
    FOREIGN KEY (tenant_id, reply_model_id) REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (reply_model_id),
    FOREIGN KEY (tenant_id, classify_model_id) REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (classify_model_id),
    FOREIGN KEY (tenant_id, embedding_model_id) REFERENCES ai_models (tenant_id, id) ON DELETE SET NULL (embedding_model_id)
);

CREATE TABLE ai_prompts (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    key        text        NOT NULL CHECK (key IN ('improve', 'fix', 'friendly', 'formal', 'shorter', 'reply', 'summary', 'classify')),
    content    text        NOT NULL CHECK (char_length(content) BETWEEN 1 AND 8000),
    updated_by uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, key)
);

CREATE TABLE ai_usage (
    id              uuid           PRIMARY KEY,
    tenant_id       uuid           NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    created_at      timestamptz    NOT NULL,
    feature         text           NOT NULL CHECK (feature IN ('rewrite', 'summary', 'reply', 'classify', 'embedding', 'test')),
    -- Kept when the provider or the model is deleted: the history says what was used.
    provider_id     uuid           NULL,
    provider_name   text           NOT NULL CHECK (char_length(provider_name) <= 60),
    provider_kind   text           NOT NULL CHECK (char_length(provider_kind) <= 20),
    model           text           NOT NULL CHECK (char_length(model) <= 120),
    user_id         uuid           NULL REFERENCES users (id) ON DELETE SET NULL,
    rule_id         uuid           NULL,
    conversation_id uuid           NULL,
    input_tokens    integer        NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens   integer        NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    estimated       boolean        NOT NULL DEFAULT false,
    cost_usd        numeric(14,8)  NOT NULL DEFAULT 0 CHECK (cost_usd >= 0),
    result          text           NOT NULL CHECK (char_length(result) <= 32),
    duration_ms     integer        NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
    idempotency_key text           NOT NULL CHECK (char_length(idempotency_key) BETWEEN 1 AND 120),
    CONSTRAINT ai_usage_idempotency UNIQUE (tenant_id, idempotency_key)
);
CREATE INDEX ai_usage_by_month ON ai_usage (tenant_id, created_at);
CREATE INDEX ai_usage_by_user ON ai_usage (tenant_id, user_id, created_at);

ALTER TABLE ai_providers ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_providers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_providers
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE ai_models ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_models FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_models
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE ai_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE ai_prompts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_prompts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_prompts
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE ai_usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_usage FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_usage
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE ai_usage;
DROP TABLE ai_prompts;
DROP TABLE ai_settings;
DROP TABLE ai_models;
DROP TABLE ai_providers;
