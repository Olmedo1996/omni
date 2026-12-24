-- Every query filters by tenant_id even though RLS filters too. The secret columns
-- (credentials_enc, webhook_token_enc) are only read by GetConnectionSecrets.

-- name: InsertConnection :execrows
-- 0 rows: another active connection already has (provider, external_id), in this company
-- or in any other (the unique index sees rows RLS hides). The transaction stays usable.
INSERT INTO channel_connections (
    id, tenant_id, provider, external_id, status, config, credentials_enc,
    webhook_token_enc, webhook_token_hash, key_id, connected_at, created_by, created_at, updated_at)
VALUES (
    @id, @tenant_id, @provider, @external_id, 'active', @config::jsonb, @credentials_enc,
    @webhook_token_enc, @webhook_token_hash, @key_id, @now::timestamptz, @created_by, @now::timestamptz, @now::timestamptz)
ON CONFLICT (provider, external_id) WHERE status = 'active' DO NOTHING;

-- name: GetConnection :one
SELECT id, tenant_id, provider, external_id, status, config, (key_id IS NOT NULL)::boolean AS credentials_set,
       connected_at, disconnected_at, created_at, credentials_state, credentials_version,
       webhook_state, webhook_state_code, webhook_state_at
FROM channel_connections
WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetConnectionSecrets :one
SELECT credentials_enc, webhook_token_enc, key_id, credentials_state, credentials_version
FROM channel_connections
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active';

-- name: LockConnectionSecrets :one
-- Spec 0044 §6: the secrets of an active connection, locked until the transaction ends, so
-- two renewals of its OAuth tokens store one after the other.
SELECT credentials_enc, webhook_token_enc, key_id, credentials_state, credentials_version
FROM channel_connections
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active'
FOR UPDATE;

-- name: RenewCredentials :execrows
-- Spec 0044 §6: renewed OAuth tokens of the same grant. The version and the state do not
-- change: these are the same credentials, renewed. 0 rows: replaced or disconnected since.
UPDATE channel_connections
SET credentials_enc = @credentials_enc, key_id = @key_id, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active' AND credentials_version = @version;

-- name: GetActiveByWebhookHash :one
-- The current token, or the previous one until its grace period ends (spec 0023 §4).
SELECT id, tenant_id, provider, external_id, status,
       (webhook_token_hash IS DISTINCT FROM @hash::bytea)::boolean AS via_previous,
       (webhook_token_prev_hash IS NOT NULL)::boolean AS has_previous
FROM channel_connections
WHERE tenant_id = @tenant_id AND status = 'active'
  AND (webhook_token_hash = @hash::bytea
       OR (webhook_token_prev_hash = @hash::bytea AND webhook_token_prev_until > @now::timestamptz));

-- name: GetActiveByAccount :one
-- Only the company's own connection: bound to RLS and to the explicit filter.
SELECT id FROM channel_connections
WHERE tenant_id = @tenant_id AND provider = @provider AND external_id = @external_id AND status = 'active';

-- name: ListConnectionsByIDs :many
SELECT id, tenant_id, provider, external_id, status, config, (key_id IS NOT NULL)::boolean AS credentials_set,
       connected_at, disconnected_at, created_at, credentials_state, credentials_version,
       webhook_state, webhook_state_code, webhook_state_at
FROM channel_connections
WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: DisconnectConnection :execrows
-- 0 rows: it was not active (idempotent).
UPDATE channel_connections
SET status = 'disconnected', credentials_enc = NULL, webhook_token_enc = NULL,
    webhook_token_hash = NULL, key_id = NULL, disconnected_at = @now::timestamptz, updated_at = @now::timestamptz,
    webhook_state = NULL, webhook_state_code = NULL, webhook_state_at = NULL,
    webhook_token_prev_hash = NULL, webhook_token_prev_until = NULL
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active';

-- name: ReactivateConnection :execrows
-- 0 rows: it was not disconnected. A unique_violation (23505) on
-- channel_connections_active_account means the account was taken in the meantime.
UPDATE channel_connections
SET status = 'active', config = @config::jsonb, credentials_enc = @credentials_enc,
    webhook_token_enc = @webhook_token_enc, webhook_token_hash = @webhook_token_hash,
    key_id = @key_id, connected_at = @now::timestamptz, disconnected_at = NULL, updated_at = @now::timestamptz,
    credentials_state = 'ok', credentials_state_at = @now::timestamptz, credentials_version = credentials_version + 1,
    webhook_state = NULL, webhook_state_code = NULL, webhook_state_at = NULL
WHERE tenant_id = @tenant_id AND id = @id AND status = 'disconnected';

-- name: MarkCredentialsInvalid :execrows
-- Spec 0020 §6: the provider rejected the credentials of version @version. 0 rows: they
-- were already invalid, or replaced since they were read (a rejection of the old token
-- never invalidates the new one).
UPDATE channel_connections
SET credentials_state = 'invalid', credentials_state_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active'
  AND credentials_state = 'ok' AND credentials_version = @version;

-- name: ReplaceCredentials :execrows
-- Spec 0020 §7: new verified credentials of the same account for an active connection,
-- valid again in the same statement. The webhook token does not change. 0 rows: the
-- connection is not active or is another account.
UPDATE channel_connections
SET config = @config::jsonb, credentials_enc = @credentials_enc, key_id = @key_id,
    credentials_state = 'ok', credentials_state_at = @now::timestamptz,
    credentials_version = credentials_version + 1, updated_at = @now::timestamptz,
    webhook_state = NULL, webhook_state_code = NULL, webhook_state_at = NULL
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active' AND external_id = @external_id;

-- name: SetWebhookState :execrows
-- Spec 0021 §6: the result of registering the webhook at the provider with the credentials
-- of version @version. 0 rows: the credentials changed since they were read (the result is
-- about stale ones) or the connection is no longer active.
UPDATE channel_connections
SET webhook_state = @webhook_state, webhook_state_code = sqlc.narg('webhook_state_code'),
    webhook_state_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'active' AND credentials_version = @version;
