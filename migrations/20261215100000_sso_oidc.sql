-- Spec 0022: login with each company's own OIDC provider (module sso).
-- tenant_auth_providers, tenant_auth_domains, tenant_auth_settings and sso_login_attempts
-- follow the RLS template of spec 0002. sso_domain_routes is global, like tenants: it maps
-- a verified email domain to its company for the login page, and holds nothing else.
-- auth_identities and sessions (identity, global) learn the 'oidc' method.

-- +goose Up
CREATE TABLE tenant_auth_providers (
    id                   uuid        PRIMARY KEY,           -- UUIDv7 generated in Go (ADR-0018)
    tenant_id            uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    kind                 text        NOT NULL CHECK (kind IN ('google_workspace', 'entra_id', 'keycloak', 'okta', 'oidc')),
    display_name         text        NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 60 AND display_name = btrim(display_name)),
    issuer               text        NOT NULL CHECK (char_length(issuer) BETWEEN 1 AND 500),
    client_id            text        NOT NULL CHECK (char_length(client_id) BETWEEN 1 AND 255),
    -- credcrypt blob (ADR-0040), AAD = company + row + "oidc_client_secret".
    client_secret_enc    bytea       NOT NULL,
    client_secret_key_id smallint    NOT NULL,
    secret_updated_at    timestamptz NOT NULL,
    scopes               text[]      NOT NULL DEFAULT ARRAY['openid', 'email', 'profile'],
    groups_claim         text        NOT NULL DEFAULT '' CHECK (char_length(groups_claim) <= 100),
    -- The Workspace domain a google_workspace provider requires in the hd claim.
    hosted_domain        text        NOT NULL DEFAULT '',
    status               text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'disabled')),
    tested_at            timestamptz NULL,
    version              integer     NOT NULL DEFAULT 1,
    created_by           uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CONSTRAINT tenant_auth_providers_active_tested CHECK (status <> 'active' OR tested_at IS NOT NULL)
);
CREATE UNIQUE INDEX tenant_auth_providers_name ON tenant_auth_providers (tenant_id, lower(display_name));

CREATE TABLE tenant_auth_domains (
    id                      uuid        PRIMARY KEY,
    tenant_id               uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    domain                  text        NOT NULL CHECK (char_length(domain) BETWEEN 3 AND 253 AND domain = lower(domain)),
    -- The TXT value is omni-verification=<token>; only the token is kept (it is public once
    -- published in DNS, so no hash is needed).
    verification_token      text        NOT NULL,
    verified_at             timestamptz NULL,
    created_at              timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, domain),
    UNIQUE (tenant_id, id)
);

-- Global route of a verified domain to its company. The primary key is what makes a domain
-- verified in one company at most: two concurrent verifications end with one row.
CREATE TABLE sso_domain_routes (
    domain          text PRIMARY KEY,
    -- Named like users.active_tenant_id: tenant_id is the column of tables under RLS.
    route_tenant_id uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    domain_id       uuid NOT NULL REFERENCES tenant_auth_domains (id) ON DELETE CASCADE
);
CREATE INDEX sso_domain_routes_by_tenant ON sso_domain_routes (route_tenant_id);

CREATE TABLE tenant_auth_settings (
    tenant_id              uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    password_login_enabled boolean     NOT NULL DEFAULT true,
    sso_only               boolean     NOT NULL DEFAULT false,
    sso_applies_to_admins  boolean     NOT NULL DEFAULT false,
    sso_session_max_hours  smallint    NOT NULL DEFAULT 12 CHECK (sso_session_max_hours BETWEEN 1 AND 72),
    auto_provision         boolean     NOT NULL DEFAULT true,
    default_role           text        NOT NULL DEFAULT 'agent' CHECK (default_role IN ('admin', 'supervisor', 'agent')),
    -- Ordered list of {"group": "...", "role": "admin|supervisor|agent"}; [] = no mapping.
    role_mapping           jsonb       NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(role_mapping) = 'array'),
    require_group          boolean     NOT NULL DEFAULT false,
    version                integer     NOT NULL DEFAULT 1,
    updated_at             timestamptz NOT NULL DEFAULT now()
);

-- One login in flight. The state the browser carries names the company, so the callback
-- reads it with RLS; the row is deleted when used (one use).
CREATE TABLE sso_login_attempts (
    state_hash        bytea       PRIMARY KEY,
    tenant_id         uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    provider_id       uuid        NOT NULL,
    nonce_hash        bytea       NOT NULL,
    pkce_verifier_enc bytea       NOT NULL,
    pkce_key_id       smallint    NOT NULL,
    purpose           text        NOT NULL CHECK (purpose IN ('login', 'test', 'link')),
    user_id           uuid        NULL REFERENCES users (id) ON DELETE CASCADE,
    next_path         text        NOT NULL DEFAULT '' CHECK (char_length(next_path) <= 500),
    expires_at        timestamptz NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, provider_id) REFERENCES tenant_auth_providers (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT sso_login_attempts_user CHECK ((purpose = 'login') = (user_id IS NULL))
);
CREATE INDEX sso_login_attempts_expiry ON sso_login_attempts (expires_at);

ALTER TABLE tenant_auth_providers ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_auth_providers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenant_auth_providers
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE tenant_auth_domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_auth_domains FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenant_auth_domains
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE tenant_auth_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_auth_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenant_auth_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE sso_login_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE sso_login_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sso_login_attempts
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- identity (global tables). A subject is unique per provider, not per protocol: two
-- providers may hand out the same sub. Local identities keep their old uniqueness.
ALTER TABLE auth_identities DROP CONSTRAINT auth_identities_provider_check;
ALTER TABLE auth_identities ADD CONSTRAINT auth_identities_provider_check CHECK (provider IN ('local', 'oidc'));
ALTER TABLE auth_identities
    ADD COLUMN sso_provider_id uuid NULL REFERENCES tenant_auth_providers (id) ON DELETE CASCADE,
    ADD CONSTRAINT auth_identities_oidc_has_provider CHECK ((provider = 'oidc') = (sso_provider_id IS NOT NULL));
ALTER TABLE auth_identities DROP CONSTRAINT auth_identities_provider_subject_key;
CREATE UNIQUE INDEX auth_identities_local_subject ON auth_identities (provider, subject) WHERE provider = 'local';
CREATE UNIQUE INDEX auth_identities_oidc_subject ON auth_identities (sso_provider_id, subject) WHERE provider = 'oidc';
-- One identity per user and provider: a second login of the same person under another sub
-- of the same provider is rejected, not linked twice.
CREATE UNIQUE INDEX auth_identities_oidc_one_per_user ON auth_identities (user_id, sso_provider_id) WHERE provider = 'oidc';

-- A session remembers how it was authenticated: the company whose provider did it decides
-- whether it may use that company when it is "SSO only" (spec 0022 §5.5).
ALTER TABLE sessions DROP CONSTRAINT sessions_auth_method_check;
ALTER TABLE sessions ADD CONSTRAINT sessions_auth_method_check CHECK (auth_method IN ('local', 'oidc'));
ALTER TABLE sessions
    ADD COLUMN auth_tenant_id   uuid NULL REFERENCES tenants (id) ON DELETE CASCADE,
    ADD COLUMN auth_provider_id uuid NULL REFERENCES tenant_auth_providers (id) ON DELETE SET NULL,
    ADD CONSTRAINT sessions_oidc_has_tenant CHECK ((auth_method = 'oidc') = (auth_tenant_id IS NOT NULL));

-- +goose Down
DELETE FROM sessions WHERE auth_method = 'oidc';
ALTER TABLE sessions DROP CONSTRAINT sessions_oidc_has_tenant, DROP COLUMN auth_provider_id, DROP COLUMN auth_tenant_id;
ALTER TABLE sessions DROP CONSTRAINT sessions_auth_method_check;
ALTER TABLE sessions ADD CONSTRAINT sessions_auth_method_check CHECK (auth_method IN ('local'));
DELETE FROM auth_identities WHERE provider = 'oidc';
DROP INDEX auth_identities_oidc_one_per_user;
DROP INDEX auth_identities_oidc_subject;
DROP INDEX auth_identities_local_subject;
ALTER TABLE auth_identities ADD CONSTRAINT auth_identities_provider_subject_key UNIQUE (provider, subject);
ALTER TABLE auth_identities DROP CONSTRAINT auth_identities_oidc_has_provider, DROP COLUMN sso_provider_id;
ALTER TABLE auth_identities DROP CONSTRAINT auth_identities_provider_check;
ALTER TABLE auth_identities ADD CONSTRAINT auth_identities_provider_check CHECK (provider IN ('local'));
DROP TABLE sso_login_attempts;
DROP TABLE tenant_auth_settings;
DROP TABLE sso_domain_routes;
DROP TABLE tenant_auth_domains;
DROP TABLE tenant_auth_providers;
