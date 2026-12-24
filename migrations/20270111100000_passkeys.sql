-- Spec 0046 (second part): passkeys, and the WebAuthn ceremonies in progress.
--
-- Global like user_mfa and trusted_devices (ADR-0006, ADR-0031): they belong to the person
-- and are read only with the user of a validated session, of a login challenge or of the
-- passkey itself. ADR-0050: record holds the whole credential of the library as JSON; the
-- columns are what queries and the sign counter check need.

-- +goose Up
CREATE TABLE user_passkeys (
    id              uuid        PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    credential_id   bytea       NOT NULL UNIQUE CHECK (octet_length(credential_id) BETWEEN 1 AND 1023),
    record          jsonb       NOT NULL,
    sign_count      bigint      NOT NULL DEFAULT 0 CHECK (sign_count >= 0),
    aaguid          uuid        NULL,
    backup_eligible boolean     NOT NULL DEFAULT false,
    backup_state    boolean     NOT NULL DEFAULT false,
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    created_at      timestamptz NOT NULL,
    last_used_at    timestamptz NULL
);
CREATE INDEX user_passkeys_by_user ON user_passkeys (user_id, created_at);

CREATE TABLE webauthn_challenges (
    id         uuid        PRIMARY KEY,
    token_hash bytea       NOT NULL UNIQUE,
    -- NULL for a sign-in without a known person (a discoverable passkey).
    user_id    uuid        NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL CHECK (purpose IN ('register', 'login', 'second_step')),
    session    jsonb       NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    CHECK ((purpose = 'login') = (user_id IS NULL))
);
CREATE INDEX webauthn_challenges_expired ON webauthn_challenges (expires_at);

-- +goose Down
DROP TABLE webauthn_challenges;
DROP TABLE user_passkeys;
