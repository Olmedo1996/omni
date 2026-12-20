-- Spec 0022. Every query of a company table filters by tenant_id even though RLS does too.

-- ---- providers ----

-- name: InsertProvider :exec
INSERT INTO tenant_auth_providers (
    id, tenant_id, kind, display_name, issuer, client_id, client_secret_enc, client_secret_key_id,
    secret_updated_at, scopes, groups_claim, hosted_domain, status, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @kind, @display_name, @issuer, @client_id, @client_secret_enc, @client_secret_key_id,
    @now::timestamptz, @scopes, @groups_claim, @hosted_domain, 'draft', @created_by, @now::timestamptz, @now::timestamptz);

-- name: ListProviders :many
SELECT id, tenant_id, kind, display_name, issuer, client_id, client_secret_enc, client_secret_key_id,
       secret_updated_at, scopes, groups_claim, hosted_domain, status, tested_at, version, created_at, updated_at
FROM tenant_auth_providers
WHERE tenant_id = $1
ORDER BY created_at, id;

-- name: GetProvider :one
SELECT id, tenant_id, kind, display_name, issuer, client_id, client_secret_enc, client_secret_key_id,
       secret_updated_at, scopes, groups_claim, hosted_domain, status, tested_at, version, created_at, updated_at
FROM tenant_auth_providers
WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountProviders :one
SELECT count(*) FROM tenant_auth_providers WHERE tenant_id = $1;

-- name: UpdateProvider :one
-- Optimistic: 0 rows when the version moved (or the row is gone).
UPDATE tenant_auth_providers
SET display_name = @display_name, issuer = @issuer, client_id = @client_id,
    client_secret_enc = @client_secret_enc, client_secret_key_id = @client_secret_key_id,
    secret_updated_at = @secret_updated_at, scopes = @scopes, groups_claim = @groups_claim,
    hosted_domain = @hosted_domain, status = @status, tested_at = @tested_at,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING version;

-- name: MarkProviderTested :exec
UPDATE tenant_auth_providers
SET tested_at = @now::timestamptz, updated_at = @now::timestamptz, version = version + 1
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteProvider :execrows
DELETE FROM tenant_auth_providers WHERE tenant_id = @tenant_id AND id = @id AND version = @version;

-- name: CountActiveTestedProviders :one
SELECT count(*) FROM tenant_auth_providers
WHERE tenant_id = $1 AND status = 'active' AND tested_at IS NOT NULL;

-- ---- domains ----

-- name: InsertDomain :execrows
INSERT INTO tenant_auth_domains (id, tenant_id, domain, verification_token, created_at)
VALUES (@id, @tenant_id, @domain, @verification_token, @now::timestamptz)
ON CONFLICT (tenant_id, domain) DO NOTHING;

-- name: ListDomains :many
SELECT id, tenant_id, domain, verification_token, verified_at, created_at
FROM tenant_auth_domains
WHERE tenant_id = $1
ORDER BY domain;

-- name: GetDomain :one
SELECT id, tenant_id, domain, verification_token, verified_at, created_at
FROM tenant_auth_domains
WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertDomainRoute :execrows
-- 0 rows: the domain is verified already, here or in another company.
INSERT INTO sso_domain_routes (domain, route_tenant_id, domain_id)
VALUES (@domain, @route_tenant_id, @domain_id)
ON CONFLICT (domain) DO NOTHING;

-- name: GetDomainRoute :one
SELECT route_tenant_id, domain_id FROM sso_domain_routes WHERE domain = $1;

-- name: MarkDomainVerified :exec
UPDATE tenant_auth_domains SET verified_at = coalesce(verified_at, @now::timestamptz)
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteDomain :execrows
-- Its route goes with it (ON DELETE CASCADE).
DELETE FROM tenant_auth_domains WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountVerifiedDomains :one
SELECT count(*) FROM tenant_auth_domains WHERE tenant_id = $1 AND verified_at IS NOT NULL;

-- name: IsDomainVerifiedHere :one
SELECT EXISTS (
    SELECT 1 FROM tenant_auth_domains
    WHERE tenant_id = @tenant_id AND domain = @domain AND verified_at IS NOT NULL);

-- ---- settings ----

-- name: GetSettings :one
SELECT password_login_enabled, sso_only, sso_applies_to_admins, sso_session_max_hours, auto_provision,
       default_role, role_mapping, require_group, mfa_required, version
FROM tenant_auth_settings
WHERE tenant_id = $1;

-- name: LockSettings :one
-- Creates the default row when missing, then locks it: every change that could lock the
-- company out (SSO only, last provider, last domain) takes this lock first.
INSERT INTO tenant_auth_settings (tenant_id) VALUES ($1)
ON CONFLICT (tenant_id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id
RETURNING password_login_enabled, sso_only, sso_applies_to_admins, sso_session_max_hours, auto_provision,
          default_role, role_mapping, require_group, mfa_required, version;

-- name: UpdateSettings :one
UPDATE tenant_auth_settings
SET password_login_enabled = @password_login_enabled, sso_only = @sso_only,
    sso_applies_to_admins = @sso_applies_to_admins, sso_session_max_hours = @sso_session_max_hours,
    auto_provision = @auto_provision, default_role = @default_role, role_mapping = @role_mapping,
    require_group = @require_group, mfa_required = @mfa_required, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND version = @version
RETURNING version;

-- name: ListMFARequiringTenants :many
-- Spec 0036, inside tx.ForUser: the auth_settings_read_own policy shows only the settings of
-- the person's own companies; the subquery says the same thing explicitly.
SELECT s.tenant_id FROM tenant_auth_settings s
WHERE s.mfa_required
  AND s.tenant_id IN (SELECT m.tenant_id FROM memberships m WHERE m.user_id = @user_id)
ORDER BY s.tenant_id;

-- ---- login attempts ----

-- name: InsertAttempt :exec
INSERT INTO sso_login_attempts (state_hash, tenant_id, provider_id, nonce_hash, pkce_verifier_enc, pkce_key_id,
    purpose, user_id, next_path, expires_at, created_at)
VALUES (@state_hash, @tenant_id, @provider_id, @nonce_hash, @pkce_verifier_enc, @pkce_key_id,
    @purpose, @user_id, @next_path, @expires_at, @now::timestamptz);

-- name: ConsumeAttempt :one
-- One use: of two callbacks with the same state only one gets the row.
DELETE FROM sso_login_attempts
WHERE tenant_id = @tenant_id AND state_hash = @state_hash AND expires_at > @now::timestamptz
RETURNING provider_id, nonce_hash, pkce_verifier_enc, pkce_key_id, purpose, user_id, next_path;

-- name: DeleteExpiredAttempts :execrows
-- Cleanup job, one company at a time (RLS hides other companies' rows).
DELETE FROM sso_login_attempts WHERE tenant_id = @tenant_id AND expires_at <= @before::timestamptz;

-- name: ListTenantIDs :many
-- Global: the companies the cleanup job visits.
SELECT id FROM tenants ORDER BY id;

-- ---- re-encryption (spec 0023 §4) ----

-- name: ListStaleSecretProviders :many
-- Providers whose client secret is sealed with another key than the active one. Rows another
-- transaction holds (an admin saving the provider) are skipped and done on the next pass.
SELECT id, client_secret_enc, client_secret_key_id, version
FROM tenant_auth_providers
WHERE tenant_id = @tenant_id AND client_secret_key_id <> @current_key_id
ORDER BY id
LIMIT @lim
FOR UPDATE SKIP LOCKED;

-- name: ResealProviderSecret :execrows
-- The same secret sealed with the active key. The version does not move: nothing an admin
-- sees changed. 0 rows: the row changed since it was read.
UPDATE tenant_auth_providers
SET client_secret_enc = @client_secret_enc, client_secret_key_id = @client_secret_key_id
WHERE tenant_id = @tenant_id AND id = @id AND client_secret_key_id = @old_key_id AND version = @version;
