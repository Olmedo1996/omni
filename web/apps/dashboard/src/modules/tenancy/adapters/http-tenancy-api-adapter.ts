import {
  acceptInvitation,
  acceptInvitationNew,
  createInvitation,
  createTenant,
  getSetupStatus,
  getTenant,
  leaveTenant,
  listInvitations,
  listMembers,
  listMyTenants,
  previewInvitation,
  removeMember,
  resendInvitation,
  revokeInvitation,
  runSetup,
  setActiveTenant,
  updateMember,
  updateTenant,
} from '@omni/api-client';
import { customFetch, setExpectedTenant } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import { type CustomRoleRef, isScope } from '../domain/custom-role';
import {
  AccountExistsError,
  ActiveTenantChangedError,
  AlreadyMemberError,
  EmailMismatchError,
  EmailNotVerifiedError,
  type FieldError,
  ForbiddenError,
  InvalidInvitationError,
  InvalidSetupCodeError,
  InvitationNotPendingError,
  InvitationPendingError,
  LastAdminError,
  MfaOtherCompaniesError,
  NoActiveTenantError,
  NotFoundError,
  RateLimitedError,
  RoleLimitError,
  RoleNameTakenError,
  SetupDoneError,
  TenantCreationDisabledError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import type { AccountState, Invitation, InvitationPreview, Member, NewAccount, SetupInput } from '../domain/member';
import { isRole, type Role } from '../domain/role';
import type { ActiveTenant, MyTenants, NewTenant, SettingsChanges, TenantSettings } from '../domain/tenant';
import type { TenancyApiPort } from '../ports/tenancy-api-port';

/** What every generated function resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const date = (v: unknown): Date | null => (str(v) ? new Date(v) : null);

/** Thrown when a 2xx body does not have the shape of the contract. */
const bad = (res: Res) => new ApiError(res.status);

const CODES: Record<string, () => Error> = {
  no_active_tenant: () => new NoActiveTenantError(),
  active_tenant_changed: () => new ActiveTenantChangedError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
  last_admin: () => new LastAdminError(),
  version_conflict: () => new VersionConflictError(),
  already_member: () => new AlreadyMemberError(),
  mfa_other_companies: () => new MfaOtherCompaniesError(),
  invitation_pending: () => new InvitationPendingError(),
  invitation_not_pending: () => new InvitationNotPendingError(),
  invalid_token: () => new InvalidInvitationError(),
  invitation_email_mismatch: () => new EmailMismatchError(),
  account_exists: () => new AccountExistsError(),
  tenant_creation_disabled: () => new TenantCreationDisabledError(),
  email_not_verified: () => new EmailNotVerifiedError(),
  invalid_setup_code: () => new InvalidSetupCodeError(),
  setup_done: () => new SetupDoneError(),
  role_name_taken: () => new RoleNameTakenError(),
  role_limit: () => new RoleLimitError(),
};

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
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

function ensureStatus(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

function role(res: Res, v: unknown): Role {
  if (!isRole(v)) throw bad(res);
  return v;
}

function toActive(res: Res): ActiveTenant {
  const d = res.data;
  if (!isRec(d) || !str(d.id) || !str(d.name)) throw bad(res);
  return { id: d.id, name: d.name, role: role(res, d.role) };
}

function toSettings(res: Res): TenantSettings {
  const d = res.data;
  if (!isRec(d) || !str(d.id) || !str(d.name) || !str(d.time_zone) || typeof d.version !== 'number') throw bad(res);
  return {
    id: d.id,
    name: d.name,
    defaultLocale: d.default_locale === 'en' ? 'en' : 'es',
    timeZone: d.time_zone,
    version: d.version,
    myRole: role(res, d.my_role),
  };
}

/** The custom role of a member or a company of the person (spec 0056); null when none. */
export function toCustomRef(d: unknown): CustomRoleRef | null {
  if (!isRec(d) || !str(d.id) || !str(d.name)) return null;
  return { id: d.id, name: d.name, scope: isScope(d.conversation_scope) ? d.conversation_scope : 'all' };
}

export function toMember(res: Res, m: unknown): Member {
  if (!isRec(m) || !str(m.user_id) || !str(m.display_name) || !str(m.email) || !str(m.joined_at)) throw bad(res);
  return {
    userId: m.user_id,
    displayName: m.display_name,
    email: m.email,
    role: role(res, m.role),
    customRole: toCustomRef(m.custom_role),
    joinedAt: new Date(m.joined_at),
    ...(typeof m.mfa_enabled === 'boolean' ? { mfaEnabled: m.mfa_enabled } : {}),
  };
}

function toInvitation(res: Res, i: unknown): Invitation {
  if (!isRec(i) || !str(i.id) || !str(i.email) || !str(i.expires_at) || !isRec(i.invited_by)) throw bad(res);
  return {
    id: i.id,
    email: i.email,
    role: role(res, i.role),
    status: i.status === 'expired' ? 'expired' : 'pending',
    invitedBy: {
      userId: str(i.invited_by.user_id) ? i.invited_by.user_id : null,
      displayName: str(i.invited_by.display_name) ? i.invited_by.display_name : '',
    },
    expiresAt: new Date(i.expires_at),
    lastSentAt: date(i.last_sent_at),
  };
}

function items(res: Res): unknown[] {
  if (!isRec(res.data) || !Array.isArray(res.data.items)) throw bad(res);
  return res.data.items as unknown[];
}

const ACCOUNT_STATES: readonly AccountState[] = ['none', 'unverified', 'verified'];

/** Every answer that names the session's active company tells custom-fetch to send it as X-Omni-Tenant. */
function remember(t: ActiveTenant): ActiveTenant {
  setExpectedTenant(t.id);
  return t;
}

/**
 * Implements the port with the client generated by Orval from the OpenAPI contract (ADR-0017).
 * Credentials, X-CSRF-Token and X-Omni-Tenant are added by custom-fetch.ts.
 */
export class HttpTenancyApiAdapter implements TenancyApiPort {
  async listMyTenants(): Promise<MyTenants> {
    const res = await listMyTenants();
    ensureStatus(res, 200);
    const list = items(res).map((t) => {
      if (!isRec(t) || !str(t.id) || !str(t.name)) throw bad(res);
      return {
        id: t.id,
        name: t.name,
        role: role(res, t.role),
        lastUsedAt: date(t.last_used_at),
        permissions: Array.isArray(t.permissions) ? t.permissions.filter(str) : undefined,
        customRole: toCustomRef(t.custom_role),
      };
    });
    const active = isRec(res.data) && str(res.data.active_tenant_id) ? res.data.active_tenant_id : null;
    setExpectedTenant(active);
    return { items: list, activeTenantId: active };
  }

  async setActiveTenant(tenantId: string): Promise<ActiveTenant> {
    const res = await setActiveTenant({ tenant_id: tenantId });
    ensureStatus(res, 200);
    return remember(toActive(res));
  }

  async createTenant(input: NewTenant): Promise<ActiveTenant> {
    const res = await createTenant({
      name: input.name,
      default_locale: input.defaultLocale,
      time_zone: input.timeZone,
    });
    ensureStatus(res, 201);
    return remember(toActive(res));
  }

  async getTenant(): Promise<TenantSettings> {
    const res = await getTenant();
    ensureStatus(res, 200);
    return toSettings(res);
  }

  async updateTenant(changes: SettingsChanges, version: number): Promise<TenantSettings> {
    const res = await updateTenant({
      name: changes.name,
      default_locale: changes.defaultLocale,
      time_zone: changes.timeZone,
      version,
    });
    ensureStatus(res, 200);
    return toSettings(res);
  }

  async listMembers(): Promise<Member[]> {
    const res = await listMembers();
    ensureStatus(res, 200);
    return items(res).map((m) => toMember(res, m));
  }

  async updateMember(userId: string, newRole: Role): Promise<Member> {
    const res = await updateMember(userId, { role: newRole });
    ensureStatus(res, 200);
    return toMember(res, res.data);
  }

  async resetMemberMfa(userId: string): Promise<void> {
    // customFetch keeps this admin-only call out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/tenant/members/${encodeURIComponent(userId)}/mfa/reset`, {
      method: 'POST',
    });
    ensureStatus(res, 204);
  }

  async removeMember(userId: string): Promise<void> {
    ensureStatus(await removeMember(userId), 204);
  }

  async leaveTenant(): Promise<void> {
    ensureStatus(await leaveTenant(), 204);
  }

  async listInvitations(): Promise<Invitation[]> {
    const res = await listInvitations();
    ensureStatus(res, 200);
    return items(res).map((i) => toInvitation(res, i));
  }

  async createInvitation(email: string, newRole: Role): Promise<Invitation> {
    const res = await createInvitation({ email, role: newRole });
    ensureStatus(res, 201);
    return toInvitation(res, res.data);
  }

  async resendInvitation(id: string): Promise<void> {
    ensureStatus(await resendInvitation(id), 202);
  }

  async revokeInvitation(id: string): Promise<void> {
    ensureStatus(await revokeInvitation(id), 204);
  }

  async previewInvitation(token: string): Promise<InvitationPreview> {
    const res = await previewInvitation({ token });
    ensureStatus(res, 200);
    const d = res.data;
    if (!isRec(d) || !str(d.tenant_name) || !str(d.email) || !ACCOUNT_STATES.includes(d.account_state as AccountState))
      throw bad(res);
    return {
      tenantName: d.tenant_name,
      inviterName: str(d.inviter_name) ? d.inviter_name : '',
      email: d.email,
      role: role(res, d.role),
      accountState: d.account_state as AccountState,
    };
  }

  async acceptInvitation(token: string): Promise<ActiveTenant> {
    const res = await acceptInvitation({ token });
    ensureStatus(res, 200);
    return remember(toActive(res));
  }

  async acceptInvitationNew(token: string, account: NewAccount): Promise<void> {
    ensureStatus(
      await acceptInvitationNew({ token, display_name: account.displayName, password: account.password }),
      204,
    );
  }

  async getSetupStatus(): Promise<{ available: boolean }> {
    const res = await getSetupStatus();
    ensureStatus(res, 200);
    if (!isRec(res.data) || typeof res.data.available !== 'boolean') throw bad(res);
    return { available: res.data.available };
  }

  async runSetup(input: SetupInput): Promise<void> {
    ensureStatus(
      await runSetup({
        code: input.code,
        email: input.email,
        display_name: input.displayName,
        password: input.password,
        tenant_name: input.tenantName,
        time_zone: input.timeZone,
      }),
      201,
    );
  }
}
