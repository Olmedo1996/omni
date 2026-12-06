-- Spec 0001: global users (no tenant_id). Tenant access comes from memberships (spec 0004);
-- credentials and login methods live in auth_identities (spec 0003, ADR-0031).

-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id           uuid        PRIMARY KEY,          -- UUIDv7 generated in Go (ADR-0018)
    email        citext      NOT NULL UNIQUE,      -- case-insensitive unique email
    display_name text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
-- The citext extension stays: later migrations may use it.
DROP TABLE users;
