-- Spec 0048: the AI assistant of a company.

-- name: GetAssistant :one
SELECT * FROM ai_assistants WHERE tenant_id = @tenant_id;

-- name: SaveAssistant :one
-- @expected_version = 0 creates it; otherwise the version must match (409).
INSERT INTO ai_assistants (tenant_id, enabled, name, guidelines, guardrails, handoff_message, model_id, max_replies,
                           memory_source, memory_avoid, contact_attributes, actions, version, updated_by, updated_at)
SELECT @tenant_id, @enabled, @name, @guidelines, @guardrails, @handoff_message, sqlc.narg('model_id')::uuid, @max_replies,
       @memory_source, @memory_avoid, @contact_attributes::text[], @actions::jsonb, 1, sqlc.narg('updated_by')::uuid, @now
WHERE @expected_version::int = 0
ON CONFLICT (tenant_id) DO NOTHING
RETURNING *;

-- name: UpdateAssistant :one
UPDATE ai_assistants
SET enabled = @enabled, name = @name, guidelines = @guidelines, guardrails = @guardrails, handoff_message = @handoff_message,
    model_id = sqlc.narg('model_id')::uuid, max_replies = @max_replies,
    memory_source = @memory_source, memory_avoid = @memory_avoid, contact_attributes = @contact_attributes::text[], actions = @actions::jsonb, version = version + 1,
    updated_by = sqlc.narg('updated_by')::uuid, updated_at = @now
WHERE tenant_id = @tenant_id AND version = @expected_version::int
RETURNING *;
