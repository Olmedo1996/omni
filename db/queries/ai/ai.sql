-- Queries of the AI foundation (spec 0040). Row level security keeps every query inside the
-- company of the transaction; prices and costs travel as integers (1e-6 and 1e-8 USD).

-- name: ListProviders :many
SELECT id, kind, name, base_url, (key_ciphertext IS NOT NULL)::boolean AS has_key, key_last4, last_error,
       last_error_at, last_ok_at, version, created_at, updated_at
FROM ai_providers ORDER BY lower(name), id;

-- name: GetProvider :one
SELECT id, kind, name, base_url, key_ciphertext, key_key_id, key_last4, last_error,
       last_error_at, last_ok_at, version, created_at, updated_at
FROM ai_providers WHERE id = @id;

-- name: InsertProvider :one
INSERT INTO ai_providers (id, tenant_id, kind, name, base_url, key_ciphertext, key_key_id, key_last4, created_at, updated_at)
VALUES (@id, @tenant_id, @kind, @name, @base_url, @key_ciphertext, @key_key_id, @key_last4, @now, @now)
RETURNING version, created_at, updated_at;

-- name: UpdateProvider :one
UPDATE ai_providers SET
    name = @name, base_url = @base_url,
    key_ciphertext = CASE WHEN @set_key::boolean THEN sqlc.narg(key_ciphertext)::bytea ELSE key_ciphertext END,
    key_key_id = CASE WHEN @set_key::boolean THEN sqlc.narg(key_key_id)::smallint ELSE key_key_id END,
    key_last4 = CASE WHEN @set_key::boolean THEN @key_last4 ELSE key_last4 END,
    -- A new key or address deserves a new test: the last result no longer says anything.
    last_error = CASE WHEN @set_key::boolean OR base_url <> @base_url THEN NULL ELSE last_error END,
    last_error_at = CASE WHEN @set_key::boolean OR base_url <> @base_url THEN NULL ELSE last_error_at END,
    last_ok_at = CASE WHEN @set_key::boolean OR base_url <> @base_url THEN NULL ELSE last_ok_at END,
    version = version + 1, updated_at = @now
WHERE id = @id AND version = @version
RETURNING version, last_error, last_error_at, last_ok_at, updated_at;

-- name: DeleteProvider :execrows
DELETE FROM ai_providers WHERE id = @id;

-- name: MarkProviderOK :execrows
UPDATE ai_providers SET last_ok_at = @now, last_error = NULL, last_error_at = NULL WHERE id = @id;

-- name: MarkProviderError :execrows
UPDATE ai_providers SET last_error = @reason, last_error_at = @now WHERE id = @id;

-- name: ListModels :many
SELECT id, provider_id, model, purpose,
       (input_price_per_mtok * 1000000)::bigint AS input_micros,
       (output_price_per_mtok * 1000000)::bigint AS output_micros,
       (price_per_minute * 1000000)::bigint AS minute_micros, vision, version
FROM ai_models ORDER BY lower(model), id;

-- name: GetModel :one
SELECT id, provider_id, model, purpose,
       (input_price_per_mtok * 1000000)::bigint AS input_micros,
       (output_price_per_mtok * 1000000)::bigint AS output_micros,
       (price_per_minute * 1000000)::bigint AS minute_micros, vision, version
FROM ai_models WHERE id = @id;

-- name: InsertModel :one
INSERT INTO ai_models (id, tenant_id, provider_id, model, purpose, input_price_per_mtok, output_price_per_mtok,
                       price_per_minute, vision, created_at, updated_at)
VALUES (@id, @tenant_id, @provider_id, @model, @purpose,
        (@input_micros::bigint)::numeric / 1000000, (@output_micros::bigint)::numeric / 1000000,
        (@minute_micros::bigint)::numeric / 1000000, @vision, @now, @now)
RETURNING version;

-- name: UpdateModel :one
UPDATE ai_models SET model = @model,
    input_price_per_mtok = (@input_micros::bigint)::numeric / 1000000,
    output_price_per_mtok = (@output_micros::bigint)::numeric / 1000000,
    price_per_minute = (@minute_micros::bigint)::numeric / 1000000, vision = @vision,
    version = version + 1, updated_at = @now
WHERE id = @id AND version = @version
RETURNING version;

-- name: DeleteModel :execrows
DELETE FROM ai_models WHERE id = @id;

-- name: GetSettings :one
SELECT enabled, rewrite_model_id, summary_model_id, reply_model_id, classify_model_id, embedding_model_id,
       copilot_model_id, transcription_model_id, auto_transcribe, vision_model_id, auto_read_images, tone_model_id, auto_tone, tone_raises_priority, (monthly_budget_usd IS NOT NULL)::boolean AS has_budget,
       COALESCE(monthly_budget_usd * 100, 0)::bigint AS budget_cents, daily_calls_per_user, version
FROM ai_settings WHERE tenant_id = @tenant_id;

-- name: InsertSettings :one
INSERT INTO ai_settings (tenant_id, enabled, rewrite_model_id, summary_model_id, reply_model_id, classify_model_id,
                         embedding_model_id, copilot_model_id, transcription_model_id, auto_transcribe, vision_model_id, auto_read_images,
                         tone_model_id, auto_tone, tone_raises_priority, monthly_budget_usd, daily_calls_per_user, updated_at)
VALUES (@tenant_id, @enabled, @rewrite_model_id, @summary_model_id, @reply_model_id, @classify_model_id,
        @embedding_model_id, @copilot_model_id, @transcription_model_id, @auto_transcribe, @vision_model_id, @auto_read_images, @tone_model_id, @auto_tone, @tone_raises_priority, (sqlc.narg(budget_cents)::bigint)::numeric / 100, @daily_calls_per_user, @now)
ON CONFLICT (tenant_id) DO NOTHING
RETURNING version;

-- name: UpdateSettings :one
UPDATE ai_settings SET enabled = @enabled, rewrite_model_id = @rewrite_model_id, summary_model_id = @summary_model_id,
    reply_model_id = @reply_model_id, classify_model_id = @classify_model_id, embedding_model_id = @embedding_model_id,
    copilot_model_id = @copilot_model_id, transcription_model_id = @transcription_model_id,
    auto_transcribe = @auto_transcribe, vision_model_id = @vision_model_id, auto_read_images = @auto_read_images,
    tone_model_id = @tone_model_id, auto_tone = @auto_tone, tone_raises_priority = @tone_raises_priority, monthly_budget_usd = (sqlc.narg(budget_cents)::bigint)::numeric / 100, daily_calls_per_user = @daily_calls_per_user,
    warned_80_month = NULL, warned_100_month = NULL, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND version = @version
RETURNING version;

-- name: MarkWarned80 :execrows
UPDATE ai_settings SET warned_80_month = @month
WHERE tenant_id = @tenant_id AND warned_80_month IS DISTINCT FROM @month;

-- name: MarkWarned100 :execrows
UPDATE ai_settings SET warned_100_month = @month
WHERE tenant_id = @tenant_id AND warned_100_month IS DISTINCT FROM @month;

-- name: ListPrompts :many
SELECT key, content, updated_by, updated_at FROM ai_prompts ORDER BY key;

-- name: PutPrompt :exec
INSERT INTO ai_prompts (tenant_id, key, content, updated_by, updated_at)
VALUES (@tenant_id, @key, @content, @updated_by, @updated_at)
ON CONFLICT (tenant_id, key) DO UPDATE SET content = EXCLUDED.content, updated_by = EXCLUDED.updated_by,
    updated_at = EXCLUDED.updated_at;

-- name: DeletePrompt :exec
DELETE FROM ai_prompts WHERE key = @key;

-- name: SpentSince :one
SELECT COALESCE(sum(cost_usd * 100000000), 0)::bigint FROM ai_usage WHERE created_at >= @since;

-- name: CallsSince :one
SELECT count(*) FROM ai_usage WHERE user_id = @user_id AND created_at >= @since AND result = 'ok';

-- name: InsertUsage :execrows
INSERT INTO ai_usage (id, tenant_id, created_at, feature, provider_id, provider_name, provider_kind, model, user_id,
                      rule_id, conversation_id, input_tokens, output_tokens, estimated, cost_usd, result, duration_ms,
                      idempotency_key, audio_seconds)
VALUES (@id, @tenant_id, @created_at, @feature, @provider_id, @provider_name, @provider_kind, @model, @user_id,
        @rule_id, @conversation_id, @input_tokens, @output_tokens, @estimated, (@cost_e8::bigint)::numeric / 100000000,
        @result, @duration_ms, @idempotency_key, @audio_seconds)
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING;

-- name: UsageByGroup :many
-- The usage of a period grouped by provider, model, feature or person. A call of a rule has
-- no person: it groups as "automation"; a deleted person as "deleted".
SELECT (CASE @grp::text
            WHEN 'provider' THEN provider_name
            WHEN 'model' THEN provider_name || ' · ' || model
            WHEN 'feature' THEN feature
            ELSE COALESCE(user_id::text, CASE WHEN rule_id IS NOT NULL THEN 'automation' ELSE 'deleted' END)
        END)::text AS key,
       count(*) AS calls,
       count(*) FILTER (WHERE result <> 'ok') AS failed,
       COALESCE(sum(input_tokens), 0)::bigint AS input_tokens,
       COALESCE(sum(output_tokens), 0)::bigint AS output_tokens,
       COALESCE(sum(cost_usd * 100000000), 0)::bigint AS cost_e8,
       count(*) FILTER (WHERE estimated) AS estimated,
       COALESCE(sum(audio_seconds), 0)::bigint AS audio_seconds
FROM ai_usage
WHERE created_at >= @from_at AND created_at < @to_at
GROUP BY 1
ORDER BY cost_e8 DESC, calls DESC, key;

-- name: ListTenantIDs :many
SELECT id FROM tenants ORDER BY id;

-- name: PurgeUsage :execrows
DELETE FROM ai_usage u WHERE u.id IN (
    SELECT o.id FROM ai_usage o WHERE o.created_at < @before ORDER BY o.created_at LIMIT @lim
);

-- name: CopilotAnswer :one
-- The answer a request already got (a retry of the request).
SELECT content, sources FROM copilot_turns
WHERE request_key = @request_key AND role = 'assistant';

-- name: ListCopilotTurns :many
-- The newest turns of a person about a conversation, oldest first.
SELECT t.id, t.role, t.content, t.sources, t.created_at FROM (
    SELECT o.id, o.role, o.content, o.sources, o.created_at FROM copilot_turns o
    WHERE o.conversation_id = @conversation_id AND o.user_id = @user_id
    ORDER BY o.created_at DESC LIMIT @lim
) t ORDER BY t.created_at;

-- name: InsertCopilotTurn :execrows
INSERT INTO copilot_turns (id, tenant_id, conversation_id, user_id, role, content, sources, request_key, created_at)
VALUES (@id, @tenant_id, @conversation_id, @user_id, @role, @content, @sources, @request_key, @created_at)
ON CONFLICT (tenant_id, request_key, role) DO NOTHING;

-- name: TrimCopilotTurns :execrows
-- Keeps the newest turns of a person about a conversation.
DELETE FROM copilot_turns c WHERE c.id IN (
    SELECT o.id FROM copilot_turns o
    WHERE o.conversation_id = @conversation_id AND o.user_id = @user_id
    ORDER BY o.created_at DESC OFFSET @keep
);

-- name: ClearCopilotTurns :execrows
DELETE FROM copilot_turns WHERE conversation_id = @conversation_id AND user_id = @user_id;

-- name: PurgeCopilotTurns :execrows
DELETE FROM copilot_turns c WHERE c.id IN (
    SELECT o.id FROM copilot_turns o WHERE o.created_at < @before ORDER BY o.created_at LIMIT @lim
);
