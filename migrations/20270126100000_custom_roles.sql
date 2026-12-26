-- Spec 0056: roles a company makes. A custom role is the agent's permissions plus the extra
-- ones it lists, and a scope of the conversations its members see. A member with a custom
-- role keeps role 'agent' in memberships, so every check of the fixed roles stays as it was.

-- +goose Up
CREATE TABLE custom_roles (
    id                 uuid        PRIMARY KEY,
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name               text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    description        text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 200),
    conversation_scope text        NOT NULL DEFAULT 'all'
        CHECK (conversation_scope IN ('all', 'unassigned_and_own', 'participating')),
    permissions        text[]      NOT NULL DEFAULT '{}',
    version            int         NOT NULL DEFAULT 1,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX custom_roles_name ON custom_roles (tenant_id, lower(name));

ALTER TABLE memberships ADD COLUMN custom_role_id uuid NULL;
ALTER TABLE memberships ADD CONSTRAINT memberships_custom_role
  FOREIGN KEY (tenant_id, custom_role_id) REFERENCES custom_roles (tenant_id, id) ON DELETE RESTRICT;
ALTER TABLE memberships ADD CONSTRAINT memberships_custom_role_is_agent
  CHECK (custom_role_id IS NULL OR role = 'agent');
CREATE INDEX memberships_by_custom_role ON memberships (custom_role_id) WHERE custom_role_id IS NOT NULL;

ALTER TABLE custom_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE custom_roles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON custom_roles
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
-- ADR-0037: read-only, the custom roles of the user's own memberships (tx.ForUser), so
-- "my companies" can say what the user may do in each one.
CREATE POLICY custom_roles_read_own ON custom_roles FOR SELECT
  USING (EXISTS (
    SELECT 1 FROM memberships m
    WHERE m.custom_role_id = custom_roles.id
      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid));

-- +goose Down
DROP POLICY custom_roles_read_own ON custom_roles;
ALTER TABLE memberships DROP CONSTRAINT memberships_custom_role_is_agent;
ALTER TABLE memberships DROP CONSTRAINT memberships_custom_role;
ALTER TABLE memberships DROP COLUMN custom_role_id;
DROP TABLE custom_roles;
