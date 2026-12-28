-- Spec 0064 §4.3: the external actions of the assistant and the customer's yes.

-- name: ListExternalActions :many
SELECT * FROM ai_actions WHERE tenant_id = @tenant_id ORDER BY lower(name), id;

-- name: CountExternalActions :one
SELECT count(*)::int FROM ai_actions WHERE tenant_id = @tenant_id;

-- name: GetExternalAction :one
SELECT * FROM ai_actions WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertExternalAction :one
INSERT INTO ai_actions (id, tenant_id, name, description, method, url, auth_kind, auth_header, auth_sealed, auth_key_id,
                        headers, params, identity, body, fields, secret_sealed, secret_key_id, enabled,
                        created_by, updated_by, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @description, @method, @url, @auth_kind, @auth_header, sqlc.narg('auth_sealed'), sqlc.narg('auth_key_id'),
        @headers::jsonb, @params::jsonb, @identity, @body, @fields::text[], @secret_sealed, @secret_key_id, @enabled,
        sqlc.narg('by')::uuid, sqlc.narg('by')::uuid, @now, @now)
RETURNING *;

-- name: UpdateExternalAction :one
-- @keep_credential leaves the sealed credential as it is.
UPDATE ai_actions
SET name = @name, description = @description, method = @method, url = @url, auth_kind = @auth_kind, auth_header = @auth_header,
    auth_sealed = CASE WHEN @keep_credential::bool THEN auth_sealed ELSE sqlc.narg('auth_sealed') END,
    auth_key_id = CASE WHEN @keep_credential::bool THEN auth_key_id ELSE sqlc.narg('auth_key_id') END,
    headers = @headers::jsonb, params = @params::jsonb, identity = @identity, body = @body, fields = @fields::text[],
    enabled = @enabled, version = version + 1, updated_by = sqlc.narg('by')::uuid, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @expected_version::int
RETURNING *;

-- name: RotateExternalSecret :one
UPDATE ai_actions
SET secret_sealed = @secret_sealed, secret_key_id = @secret_key_id, version = version + 1,
    updated_by = sqlc.narg('by')::uuid, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DeleteExternalAction :execrows
DELETE FROM ai_actions WHERE tenant_id = @tenant_id AND id = @id;

-- name: TouchExternalAction :exec
UPDATE ai_actions SET last_called_at = @now, last_status = @status WHERE tenant_id = @tenant_id AND id = @id;

-- name: PendingConfirmation :one
SELECT * FROM ai_action_confirmations
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND state = 'pending';

-- name: InsertConfirmation :one
INSERT INTO ai_action_confirmations (id, tenant_id, conversation_id, action_id, input, asked_seq, created_at)
VALUES (@id, @tenant_id, @conversation_id, @action_id, @input::jsonb, @asked_seq, @now)
RETURNING *;

-- name: DecideConfirmation :one
-- Only a waiting question is decided: two taps on Sí make one call.
UPDATE ai_action_confirmations SET state = @state, decided_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND state = 'pending'
RETURNING *;

-- name: CancelConfirmations :exec
UPDATE ai_action_confirmations SET state = 'cancelled', decided_at = @now
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND state = 'pending';
