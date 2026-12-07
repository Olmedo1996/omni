-- Spec 0004: companies (tenants), memberships with fixed roles, invitations, the
-- installation row of the first-admin setup and the active company of each session.
-- tenants and installation are global (no tenant_id, no RLS), like users: tenants is the
-- root of the tenancy and only holds configuration, never data of end customers.
-- memberships and invitations follow the RLS template of spec 0002; memberships also has
-- a read-only per-user policy (ADR-0037) for "my companies" without an active company.
-- omni_app gets privileges through the default privileges of spec 0002.

-- +goose Up
CREATE TABLE tenants (
    id             uuid        PRIMARY KEY,           -- UUIDv7 generated in Go (ADR-0018)
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    default_locale text        NOT NULL DEFAULT 'es' CHECK (default_locale IN ('es', 'en')),
    time_zone      text        NOT NULL DEFAULT 'UTC',
    version        integer     NOT NULL DEFAULT 1,    -- optimistic concurrency of the settings
    created_by     uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE memberships (
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role         text        NOT NULL CHECK (role IN ('admin', 'supervisor', 'agent')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NULL,
    PRIMARY KEY (tenant_id, user_id)
);
CREATE INDEX memberships_by_user ON memberships (user_id);
CREATE INDEX memberships_admins ON memberships (tenant_id) WHERE role = 'admin';

ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON memberships
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
-- ADR-0037: read-only, the user's own memberships of every company (tx.ForUser).
CREATE POLICY memberships_read_own ON memberships FOR SELECT
  USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);

CREATE TABLE invitations (
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    email        citext      NOT NULL,
    role         text        NOT NULL CHECK (role IN ('admin', 'supervisor', 'agent')),
    invited_by   uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    token_hash   bytea       NULL UNIQUE,             -- SHA-256 of the last link sent; NULL until then
    expires_at   timestamptz NOT NULL,
    last_sent_at timestamptz NULL,
    accepted_at  timestamptz NULL,
    accepted_by  uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    revoked_at   timestamptz NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),                           -- for future composite foreign keys
    CONSTRAINT invitations_accepted_or_revoked CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);
-- At most one open (neither accepted nor revoked) invitation per company and email.
CREATE UNIQUE INDEX invitations_one_open_per_email ON invitations (tenant_id, email)
  WHERE accepted_at IS NULL AND revoked_at IS NULL;

ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON invitations
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- One row: whether the first-admin setup (/setup) is done.
CREATE TABLE installation (
    id                 boolean     PRIMARY KEY DEFAULT true CHECK (id),
    setup_completed_at timestamptz NULL
);
INSERT INTO installation (id, setup_completed_at)
SELECT true, CASE WHEN EXISTS (SELECT 1 FROM tenants) THEN now() END;

-- Owned by identity (its queries live in db/queries/identity), added here because it
-- references tenants.
ALTER TABLE sessions
    ADD COLUMN active_tenant_id uuid NULL REFERENCES tenants (id) ON DELETE SET NULL;
CREATE INDEX sessions_by_active_tenant ON sessions (user_id, active_tenant_id)
  WHERE active_tenant_id IS NOT NULL;

-- +goose Down
DROP INDEX sessions_by_active_tenant;
ALTER TABLE sessions DROP COLUMN active_tenant_id;
DROP TABLE installation;
DROP TABLE invitations;
DROP TABLE memberships;
DROP TABLE tenants;
