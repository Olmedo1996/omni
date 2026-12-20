import {
  addAuthDomain,
  checkAuthProvider,
  createAuthProvider,
  deleteAuthDomain,
  deleteAuthProvider,
  discoverSSO,
  getAuthSettings,
  getSSOTenantLogin,
  listAuthDomains,
  listAuthProviders,
  listMySSOLinks,
  startAuthProviderTest,
  startSSOLink,
  updateAuthProvider,
  updateAuthSettings,
  verifyAuthDomain,
} from '@omni/api-client';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type FieldError,
  ForbiddenError,
  NotFoundError,
  RateLimitedError,
  SsoRuleError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import {
  type Domain,
  type IssuerFields,
  type LoginOption,
  type MyLink,
  PROVIDER_KINDS,
  type Provider,
  type ProviderCheck,
  type ProviderFields,
  type ProviderKind,
  type ProviderList,
  type ProviderStatus,
  type RoleRule,
  type Settings,
  type SettingsFields,
  SSO_ROLES,
  type SsoRole,
  type TenantLogin,
} from '../domain/sso';
import type { SsoApiPort } from '../ports/sso-api-port';

/** What every generated function resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number';
const bool = (v: unknown): v is boolean => typeof v === 'boolean';
const kind = (v: unknown): v is ProviderKind => str(v) && PROVIDER_KINDS.includes(v as ProviderKind);
const role = (v: unknown): v is SsoRole => str(v) && SSO_ROLES.includes(v as SsoRole);

/** Thrown when a 2xx body does not have the shape of the contract. */
const bad = (res: Res) => new ApiError(res.status);
const etag = (version: number) => ({ headers: { 'If-Match': `"${version}"` } });

/** Codes that only need a message of their own (spec 0022 §5). */
const RULES = new Set([
  'provider_in_use',
  'provider_inactive',
  'provider_address_blocked',
  'provider_unavailable',
  'provider_error',
  'provider_protocol_error',
  'invalid_domain',
  'public_domain',
  'domain_taken',
  'domain_not_verified',
  'would_lock_out',
  'sso_session_required',
  'link_taken',
  'mfa_required_for_admin',
]);

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && str(res.data.code) ? res.data.code : undefined;
  if (code === 'validation_failed') {
    const errs = isRec(res.data) && Array.isArray(res.data.errors) ? (res.data.errors as unknown[]) : [];
    const fields: FieldError[] = errs.flatMap((e) =>
      isRec(e) && str(e.field) && str(e.code) ? [{ field: e.field, code: e.code }] : [],
    );
    return new ValidationError(fields);
  }
  if (code === 'rate_limited') {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  if (code === 'forbidden') return new ForbiddenError();
  if (code === 'not_found') return new NotFoundError();
  if (code === 'version_conflict' || res.status === 412) return new VersionConflictError();
  if (code && RULES.has(code)) return new SsoRuleError(code);
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

function ensureStatus(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

function items(res: Res): unknown[] {
  if (!isRec(res.data) || !Array.isArray(res.data.items)) throw bad(res);
  return res.data.items as unknown[];
}

function toTenantLogin(res: Res): TenantLogin {
  const d = res.data;
  if (!isRec(d) || !Array.isArray(d.providers) || !bool(d.password_allowed)) throw bad(res);
  const providers: LoginOption[] = (d.providers as unknown[]).map((p) => {
    if (!isRec(p) || !str(p.provider_id) || !str(p.display_name) || !kind(p.kind) || !str(p.start_url)) throw bad(res);
    return { providerId: p.provider_id, displayName: p.display_name, kind: p.kind, startUrl: p.start_url };
  });
  return {
    ...(str(d.tenant_id) ? { tenantId: d.tenant_id } : {}),
    ...(str(d.tenant_name) ? { tenantName: d.tenant_name } : {}),
    providers,
    passwordAllowed: d.password_allowed,
  };
}

const STATUSES: ProviderStatus[] = ['draft', 'active', 'disabled'];

function toProvider(res: Res, p: unknown = res.data): Provider {
  if (
    !isRec(p) ||
    !str(p.id) ||
    !kind(p.kind) ||
    !str(p.display_name) ||
    !str(p.issuer) ||
    !str(p.client_id) ||
    !bool(p.secret_set) ||
    !str(p.status) ||
    !STATUSES.includes(p.status as ProviderStatus) ||
    !num(p.linked_count) ||
    !num(p.version)
  ) {
    throw bad(res);
  }
  return {
    id: p.id,
    kind: p.kind,
    displayName: p.display_name,
    issuer: p.issuer,
    clientId: p.client_id,
    secretSet: p.secret_set,
    groupsClaim: str(p.groups_claim) ? p.groups_claim : '',
    hostedDomain: str(p.hosted_domain) ? p.hosted_domain : '',
    status: p.status as ProviderStatus,
    ...(str(p.tested_at) ? { testedAt: new Date(p.tested_at) } : {}),
    linkedCount: p.linked_count,
    version: p.version,
  };
}

function toDomain(res: Res, d: unknown = res.data): Domain {
  if (!isRec(d) || !str(d.id) || !str(d.domain) || !str(d.txt_name) || !str(d.txt_value) || !bool(d.verified)) {
    throw bad(res);
  }
  return { id: d.id, domain: d.domain, txtName: d.txt_name, txtValue: d.txt_value, verified: d.verified };
}

function toSettings(res: Res): Settings {
  const s = res.data;
  if (
    !isRec(s) ||
    !bool(s.password_login_enabled) ||
    !bool(s.sso_only) ||
    !bool(s.sso_applies_to_admins) ||
    !num(s.session_max_hours) ||
    !bool(s.auto_provision) ||
    !role(s.default_role) ||
    !Array.isArray(s.role_mapping) ||
    !bool(s.require_group) ||
    !bool(s.mfa_required) ||
    !num(s.members_without_mfa) ||
    !bool(s.can_require_mfa) ||
    !num(s.version) ||
    !num(s.active_providers) ||
    !num(s.verified_domains) ||
    !bool(s.session_is_sso)
  ) {
    throw bad(res);
  }
  const roleMapping: RoleRule[] = (s.role_mapping as unknown[]).map((r) => {
    if (!isRec(r) || !str(r.group) || !role(r.role)) throw bad(res);
    return { group: r.group, role: r.role };
  });
  return {
    passwordLoginEnabled: s.password_login_enabled,
    ssoOnly: s.sso_only,
    ssoAppliesToAdmins: s.sso_applies_to_admins,
    sessionMaxHours: s.session_max_hours,
    autoProvision: s.auto_provision,
    defaultRole: s.default_role,
    roleMapping,
    requireGroup: s.require_group,
    mfaRequired: s.mfa_required,
    membersWithoutMfa: s.members_without_mfa,
    canRequireMfa: s.can_require_mfa,
    version: s.version,
    activeProviders: s.active_providers,
    verifiedDomains: s.verified_domains,
    sessionIsSso: s.session_is_sso,
  };
}

function redirectUrl(res: Res): string {
  if (!isRec(res.data) || !str(res.data.redirect_url)) throw bad(res);
  return res.data.redirect_url;
}

function issuerBody(i: IssuerFields) {
  return {
    ...(i.issuer ? { issuer: i.issuer.trim() } : {}),
    ...(i.directoryId ? { directory_id: i.directoryId.trim() } : {}),
    ...(i.baseUrl ? { base_url: i.baseUrl.trim() } : {}),
    ...(i.realm ? { realm: i.realm.trim() } : {}),
  };
}

export class HttpSsoApiAdapter implements SsoApiPort {
  async discover(email: string): Promise<TenantLogin> {
    const res = await discoverSSO({ email });
    ensureStatus(res, 200);
    return toTenantLogin(res);
  }

  async tenantLogin(tenantId: string): Promise<TenantLogin> {
    const res = await getSSOTenantLogin(tenantId);
    ensureStatus(res, 200);
    return toTenantLogin(res);
  }

  async getSettings(): Promise<Settings> {
    const res = await getAuthSettings();
    ensureStatus(res, 200);
    return toSettings(res);
  }

  async updateSettings(f: SettingsFields, version: number): Promise<Settings> {
    const res = await updateAuthSettings(
      {
        password_login_enabled: f.passwordLoginEnabled,
        sso_only: f.ssoOnly,
        sso_applies_to_admins: f.ssoAppliesToAdmins,
        session_max_hours: f.sessionMaxHours,
        auto_provision: f.autoProvision,
        default_role: f.defaultRole,
        role_mapping: f.roleMapping.map((r) => ({ group: r.group, role: r.role })),
        require_group: f.requireGroup,
        mfa_required: f.mfaRequired,
      },
      etag(version),
    );
    ensureStatus(res, 200);
    return toSettings(res);
  }

  async listProviders(): Promise<ProviderList> {
    const res = await listAuthProviders();
    ensureStatus(res, 200);
    return { providers: items(res).map((p) => toProvider(res, p)), redirectUrl: redirectUrl(res) };
  }

  async createProvider(f: ProviderFields): Promise<Provider> {
    const res = await createAuthProvider({
      kind: f.kind,
      display_name: f.displayName,
      issuer: issuerBody(f.issuer),
      client_id: f.clientId,
      client_secret: f.clientSecret,
      ...(f.groupsClaim ? { groups_claim: f.groupsClaim } : {}),
      ...(f.hostedDomain ? { hosted_domain: f.hostedDomain } : {}),
    });
    ensureStatus(res, 201);
    return toProvider(res);
  }

  async updateProvider(id: string, f: Partial<ProviderFields>, version: number): Promise<Provider> {
    const res = await updateAuthProvider(
      id,
      {
        ...(f.displayName === undefined ? {} : { display_name: f.displayName }),
        ...(f.issuer === undefined ? {} : { issuer: issuerBody(f.issuer) }),
        ...(f.clientId === undefined ? {} : { client_id: f.clientId }),
        // Empty keeps the stored secret.
        ...(f.clientSecret ? { client_secret: f.clientSecret } : {}),
        ...(f.groupsClaim === undefined ? {} : { groups_claim: f.groupsClaim }),
        ...(f.hostedDomain === undefined ? {} : { hosted_domain: f.hostedDomain }),
      },
      etag(version),
    );
    ensureStatus(res, 200);
    return toProvider(res);
  }

  async setProviderStatus(id: string, status: ProviderStatus, version: number): Promise<Provider> {
    const res = await updateAuthProvider(id, { status }, etag(version));
    ensureStatus(res, 200);
    return toProvider(res);
  }

  async deleteProvider(id: string, version: number): Promise<void> {
    const res = await deleteAuthProvider(id, etag(version));
    ensureStatus(res, 204);
  }

  async checkProvider(id: string): Promise<ProviderCheck> {
    const res = await checkAuthProvider(id);
    ensureStatus(res, 200);
    const c = res.data;
    if (
      !isRec(c) ||
      !str(c.issuer) ||
      !str(c.authorization_endpoint) ||
      !str(c.token_endpoint) ||
      !num(c.key_count) ||
      !bool(c.supports_pkce)
    ) {
      throw bad(res);
    }
    return {
      issuer: c.issuer,
      authorizationEndpoint: c.authorization_endpoint,
      tokenEndpoint: c.token_endpoint,
      keyCount: c.key_count,
      supportsPkce: c.supports_pkce,
    };
  }

  async startProviderTest(id: string): Promise<string> {
    const res = await startAuthProviderTest(id);
    ensureStatus(res, 200);
    return redirectUrl(res);
  }

  async listDomains(): Promise<Domain[]> {
    const res = await listAuthDomains();
    ensureStatus(res, 200);
    return items(res).map((d) => toDomain(res, d));
  }

  async addDomain(domain: string): Promise<Domain> {
    const res = await addAuthDomain({ domain });
    ensureStatus(res, 201);
    return toDomain(res);
  }

  async verifyDomain(id: string): Promise<Domain> {
    const res = await verifyAuthDomain(id);
    ensureStatus(res, 200);
    return toDomain(res);
  }

  async deleteDomain(id: string): Promise<void> {
    const res = await deleteAuthDomain(id);
    ensureStatus(res, 204);
  }

  async listMyLinks(): Promise<MyLink[]> {
    const res = await listMySSOLinks();
    ensureStatus(res, 200);
    return items(res).map((l) => {
      if (!isRec(l) || !str(l.provider_id) || !str(l.display_name) || !kind(l.kind) || !bool(l.linked)) throw bad(res);
      return { providerId: l.provider_id, displayName: l.display_name, kind: l.kind, linked: l.linked };
    });
  }

  async startLink(providerId: string): Promise<string> {
    const res = await startSSOLink(providerId);
    ensureStatus(res, 200);
    return redirectUrl(res);
  }
}
