-- Spec 0046: browsers a person chose to remember after the second step, for 30 days.
--
-- Global like user_mfa (ADR-0006, ADR-0031): it belongs to the person and is read only by
-- the user of a checked password or of a validated session. Only the hash of the cookie's
-- secret is stored.

-- +goose Up
CREATE TABLE trusted_devices (
    id           uuid        PRIMARY KEY,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   bytea       NOT NULL UNIQUE,
    label        text        NOT NULL CHECK (char_length(label) BETWEEN 1 AND 80),
    created_at   timestamptz NOT NULL,
    last_used_at timestamptz NULL,
    expires_at   timestamptz NOT NULL CHECK (expires_at > created_at)
);
CREATE INDEX trusted_devices_by_user ON trusted_devices (user_id, created_at);
CREATE INDEX trusted_devices_expired ON trusted_devices (expires_at);

-- +goose Down
DROP TABLE trusted_devices;
