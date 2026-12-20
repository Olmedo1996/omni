-- Spec 0036: two-step sign-in with an authenticator app (TOTP) and backup codes.
--
-- The tables of identity are global, like users and sessions (ADR-0006, ADR-0031): two-step
-- sign-in belongs to the person, not to a company, and is read only by the user id of a
-- validated session or of a checked password. Only hashes are stored of the backup codes and
-- of the challenges; the TOTP secret is sealed with the credentials keyring (credcrypt).
--
-- A company can require it (tenant_auth_settings.mfa_required, sso module). The person's own
-- companies are read in tx.ForUser (ADR-0037) through a read-only policy, so the login can
-- tell whether any of them requires it.

-- +goose Up
CREATE TABLE user_mfa (
    user_id           uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    secret_ciphertext bytea       NOT NULL,
    secret_key_id     smallint    NOT NULL,
    -- NULL while pending: the secret was shown and no code confirmed it yet.
    enabled_at        timestamptz NULL,
    -- The last 30 second step a code was accepted for: only a later one is accepted (§5.1).
    last_used_step    bigint      NOT NULL DEFAULT 0,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL
);

CREATE TABLE user_mfa_backup_codes (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash  bytea       NOT NULL,
    used_at    timestamptz NULL,
    created_at timestamptz NOT NULL,
    UNIQUE (user_id, code_hash)
);
CREATE INDEX user_mfa_backup_codes_unused ON user_mfa_backup_codes (user_id) WHERE used_at IS NULL;

-- The second step of a login: one use, 5 minutes, 5 tries, bound to the password it was
-- created with (§5.5). mode 'enroll' is the setup a company requires before the session.
CREATE TABLE mfa_challenges (
    token_hash           bytea       PRIMARY KEY,
    user_id              uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    mode                 text        NOT NULL CHECK (mode IN ('verify', 'enroll')),
    password_fingerprint bytea       NOT NULL,
    attempts             smallint    NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    user_agent           text        NULL CHECK (char_length(user_agent) <= 256),
    ip                   inet        NULL,
    created_at           timestamptz NOT NULL,
    expires_at           timestamptz NOT NULL
);
CREATE INDEX mfa_challenges_by_user ON mfa_challenges (user_id);
CREATE INDEX mfa_challenges_expired ON mfa_challenges (expires_at);

ALTER TABLE tenant_auth_settings ADD COLUMN mfa_required boolean NOT NULL DEFAULT false;

-- ADR-0037: read-only, the settings of the person's own companies (tx.ForUser), so the
-- login knows whether any of them requires two-step sign-in. The memberships subquery is
-- itself limited by memberships_read_own.
CREATE POLICY auth_settings_read_own ON tenant_auth_settings FOR SELECT
  USING (tenant_id IN (
    SELECT m.tenant_id FROM memberships m
    WHERE m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
  ));

-- +goose Down
DROP POLICY auth_settings_read_own ON tenant_auth_settings;
ALTER TABLE tenant_auth_settings DROP COLUMN mfa_required;
DROP TABLE mfa_challenges;
DROP TABLE user_mfa_backup_codes;
DROP TABLE user_mfa;
