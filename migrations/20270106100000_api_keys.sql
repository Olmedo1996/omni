-- Spec 0043 (part 1): company API keys.
--
-- api_keys: a key of a company, created by an administrator. The secret is never stored:
--   only its SHA-256 (secret_hash) and its last four characters (hint) to recognise it. A key
--   acts as its own account (user_id, no password, no sign-in) and stops working when it is
--   revoked or expires.

-- +goose Up
CREATE TABLE api_keys (
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id      uuid        NOT NULL REFERENCES users (id),
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    secret_hash  bytea       NOT NULL UNIQUE CHECK (octet_length(secret_hash) = 32),
    hint         text        NOT NULL CHECK (char_length(hint) = 4),
    read_only    boolean     NOT NULL,
    expires_at   timestamptz NULL,
    created_by   uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL,
    last_used_at timestamptz NULL,
    revoked_at   timestamptz NULL,
    revoked_by   uuid        NULL REFERENCES users (id) ON DELETE SET NULL
);
-- Names are unique among the keys still in use.
CREATE UNIQUE INDEX api_keys_active_name ON api_keys (tenant_id, lower(name)) WHERE revoked_at IS NULL;
CREATE INDEX api_keys_list ON api_keys (tenant_id, created_at DESC);

ALTER TABLE api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_keys
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE api_keys;
