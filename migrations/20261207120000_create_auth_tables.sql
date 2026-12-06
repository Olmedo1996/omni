-- Spec 0003: local login. Every table here is global (no tenant_id, no RLS): users are
-- global and so are their login methods, sessions and one-time tokens (ADR-0006, ADR-0031).
-- omni_app gets privileges through the default privileges of spec 0002.

-- +goose Up
ALTER TABLE users
    ADD COLUMN email_verified_at timestamptz NULL,
    ADD COLUMN locale            text        NOT NULL DEFAULT 'es' CHECK (locale IN ('es', 'en')),
    ADD COLUMN time_zone         text        NOT NULL DEFAULT 'UTC';

-- How a user logs in. 'local' is email + password; spec 0020 widens the provider CHECK.
CREATE TABLE auth_identities (
    id                  uuid        PRIMARY KEY,              -- UUIDv7 generated in Go (ADR-0018)
    user_id             uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider            text        NOT NULL CHECK (provider IN ('local')),
    subject             text        NOT NULL,                 -- for 'local', the user id
    password_hash       text        NULL,                     -- Argon2id in PHC format
    password_changed_at timestamptz NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject),
    CONSTRAINT auth_identities_local_has_password CHECK (provider <> 'local' OR password_hash IS NOT NULL)
);
CREATE UNIQUE INDEX auth_identities_one_local_per_user ON auth_identities (user_id) WHERE provider = 'local';

-- Server sessions (ADR-0020). Only the SHA-256 of the cookie token is stored.
CREATE TABLE sessions (
    id           uuid        PRIMARY KEY,
    token_hash   bytea       NOT NULL UNIQUE,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    auth_method  text        NOT NULL CHECK (auth_method IN ('local')),
    user_agent   text        NULL CHECK (char_length(user_agent) <= 256),
    ip           inet        NULL,
    created_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    revoked_at   timestamptz NULL
);
CREATE INDEX sessions_active_by_user ON sessions (user_id) WHERE revoked_at IS NULL;

-- One-time tokens of the email links. Only their SHA-256 is stored.
CREATE TABLE auth_tokens (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL CHECK (purpose IN ('email_verification', 'password_reset')),
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX auth_tokens_unused_by_user ON auth_tokens (user_id, purpose) WHERE used_at IS NULL;

-- +goose Down
DROP TABLE auth_tokens;
DROP TABLE sessions;
DROP TABLE auth_identities;
ALTER TABLE users
    DROP COLUMN time_zone,
    DROP COLUMN locale,
    DROP COLUMN email_verified_at;
