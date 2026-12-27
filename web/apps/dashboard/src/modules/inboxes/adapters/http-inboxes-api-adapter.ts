import {
  addInboxMembers,
  archiveInbox,
  createInbox,
  disconnectInbox,
  getInbox,
  listEmailOAuthProviders,
  listInboxes,
  listInboxMembers,
  listProviders,
  reconnectInbox,
  registerInboxWebhook,
  removeInboxMember,
  replaceInboxCredentials,
  startEmailOAuth,
  updateInbox,
  updateInboxMember,
} from '@omni/api-client';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import { type EmailOAuthProvider, isEmailOAuthProvider } from '../domain/email';

import {
  ActiveTenantChangedError,
  AlreadyActiveError,
  AlreadyConnectedError,
  CapabilityUnsupportedError,
  CheckTooSoonError,
  CredentialsMissingPermissionError,
  CredentialsRejectedError,
  ExternalIdInUseError,
  ExternalIdMismatchError,
  type FieldError,
  ForbiddenError,
  InboxArchivedError,
  InboxLimitReachedError,
  InboxNameTakenError,
  InvalidMemberError,
  MailboxRejectedError,
  NoActiveTenantError,
  NotConnectedError,
  NotFoundError,
  PhoneNotInAccountError,
  ProviderUnavailableError,
  RateLimitedError,
  ReceiptNotReplayableError,
  StaleConnectionError,
  UnknownProviderError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import { HEALTH_STATES } from '../domain/health';
import type {
  Connection,
  Inbox,
  InboxChanges,
  InboxMember,
  MemberRole,
  NewInbox,
  Provider,
  Reconnection,
  WebhookRegistration,
  WebhookRegistrationCode,
} from '../domain/inbox';
import { DEFAULT_FILE_KINDS, FILE_KINDS } from '../domain/inbox';
import type { InboxesApiPort } from '../ports/inboxes-api-port';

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
  version_conflict: () => new VersionConflictError(),
  inbox_name_taken: () => new InboxNameTakenError(),
  inbox_archived: () => new InboxArchivedError(),
  already_active: () => new AlreadyActiveError(),
  external_id_in_use: () => new ExternalIdInUseError(),
  unknown_provider: () => new UnknownProviderError(),
  invalid_member: () => new InvalidMemberError(),
  credentials_rejected: () => new CredentialsRejectedError(),
  inbox_limit_reached: () => new InboxLimitReachedError(),
  external_id_mismatch: () => new ExternalIdMismatchError(),
  provider_unavailable: () => new ProviderUnavailableError(),
  receipt_not_replayable: () => new ReceiptNotReplayableError(),
  phone_not_in_business_account: () => new PhoneNotInAccountError(),
  credentials_missing_permission: () => new CredentialsMissingPermissionError(),
  not_connected: () => new NotConnectedError(),
  capability_unsupported: () => new CapabilityUnsupportedError(),
  stale_connection: () => new StaleConnectionError(),
  email_imap_login_failed: () => new MailboxRejectedError('imapLogin'),
  email_smtp_login_failed: () => new MailboxRejectedError('smtpLogin'),
  email_server_unreachable: () => new MailboxRejectedError('unreachable'),
  email_private_network: () => new MailboxRejectedError('privateNetwork'),
  email_insecure_connection: () => new MailboxRejectedError('insecure'),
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
  if (code === 'check_too_soon') {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new CheckTooSoonError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  if (code === 'already_connected') {
    const meta = isRec(res.data) && isRec(res.data.meta) ? res.data.meta : {};
    return new AlreadyConnectedError(str(meta.inbox_id) ? meta.inbox_id : null);
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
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

function strings(v: unknown): Record<string, string> | undefined {
  if (!isRec(v)) return undefined;
  return Object.fromEntries(Object.entries(v).filter((e): e is [string, string] => str(e[1])));
}

const REGISTRATION_CODES: readonly WebhookRegistrationCode[] = ['url_rejected', 'credentials_rejected', 'unavailable'];

export function toRegistration(r: unknown): WebhookRegistration | null {
  if (!isRec(r) || (r.state !== 'pending' && r.state !== 'registered' && r.state !== 'failed')) return null;
  const code = REGISTRATION_CODES.find((c) => c === r.code) ?? null;
  // A failure always has a reason; one the screen does not know reads as "unavailable".
  return { state: r.state, code: r.state === 'failed' ? (code ?? 'unavailable') : null, at: date(r.at) };
}

function toConnection(res: Res, c: unknown): Connection {
  if (!isRec(c) || !str(c.provider) || (c.status !== 'active' && c.status !== 'disconnected')) throw bad(res);
  return {
    provider: c.provider,
    status: c.status,
    externalId: str(c.external_id) ? c.external_id : undefined,
    config: strings(c.config),
    credentialsSet: typeof c.credentials_set === 'boolean' ? c.credentials_set : undefined,
    connectedAt: date(c.connected_at),
    disconnectedAt: date(c.disconnected_at),
    webhookUrl: str(c.webhook_url) ? c.webhook_url : null,
    verifyToken: str(c.verify_token) ? c.verify_token : null,
    credentialsState: c.credentials_state === 'invalid' ? 'invalid' : 'ok',
    webhookRegistration: toRegistration(c.webhook_registration),
  };
}

function toInbox(res: Res, i: unknown = res.data): Inbox {
  if (
    !isRec(i) ||
    !str(i.id) ||
    !str(i.name) ||
    !str(i.created_at) ||
    typeof i.version !== 'number' ||
    typeof i.reopen_window_days !== 'number' ||
    typeof i.member_count !== 'number'
  ) {
    throw bad(res);
  }
  return {
    id: i.id,
    name: i.name,
    replyPolicy: i.reply_policy === 'assignee_only' ? 'assignee_only' : 'open',
    reopenWindowDays: i.reopen_window_days,
    senderNameStyle: i.sender_name_style === 'professional' ? 'professional' : 'friendly',
    businessName: str(i.business_name) ? i.business_name : null,
    version: i.version,
    archived: i.archived === true,
    memberCount: i.member_count,
    myAccess: i.my_access === 'admin' ? 'admin' : 'member',
    connection: toConnection(res, i.connection),
    createdAt: new Date(i.created_at),
    healthState: HEALTH_STATES.find((h) => h === i.health_state) ?? 'unknown',
    silenceAlertHours: typeof i.silence_alert_hours === 'number' ? i.silence_alert_hours : null,
    autoAssign: i.auto_assign === true,
    autoAssignMaxPerAgent: typeof i.auto_assign_max_per_agent === 'number' ? i.auto_assign_max_per_agent : null,
    humanAgentTag: i.human_agent_tag === true,
    commentsEnabled: i.comments_enabled === true,
    incomingFileKinds: Array.isArray(i.incoming_file_kinds)
      ? FILE_KINDS.filter((k) => (i.incoming_file_kinds as unknown[]).includes(k))
      : [...DEFAULT_FILE_KINDS],
  };
}

const ROLES: readonly MemberRole[] = ['admin', 'supervisor', 'agent'];

function toMembers(res: Res): InboxMember[] {
  return items(res).map((m) => {
    if (!isRec(m) || !str(m.user_id) || !str(m.display_name) || !str(m.email) || !str(m.joined_at)) throw bad(res);
    const role = ROLES.find((r) => r === m.role);
    if (!role) throw bad(res);
    return {
      userId: m.user_id,
      displayName: m.display_name,
      email: m.email,
      role,
      joinedAt: new Date(m.joined_at),
      autoAssign: m.auto_assign !== false,
    };
  });
}

/**
 * Implements the port with the client generated by Orval from the OpenAPI contract (ADR-0017).
 * Credentials, X-CSRF-Token and X-Omni-Tenant are added by custom-fetch.ts. The credentials of
 * a request are only in the body that goes out: they are not returned, logged or stored here.
 */
export class HttpInboxesApiAdapter implements InboxesApiPort {
  async listProviders(): Promise<Provider[]> {
    const res = await listProviders();
    ensureStatus(res, 200);
    return items(res).map((p) => {
      if (!isRec(p) || !str(p.key) || !Array.isArray(p.fields)) throw bad(res);
      const caps = isRec(p.capabilities) ? p.capabilities : {};
      const int = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : 0);
      return {
        key: p.key,
        capabilities: {
          replyWindowHours: int(caps.reply_window_hours),
          templates: caps.templates === true,
          webhookVerification: caps.webhook_verification === true,
          maxTextLength: int(caps.max_text_length),
          webhookRegistration: caps.webhook_registration === true,
          email: caps.email === true,
          humanAgentWindowHours: int(caps.human_agent_window_hours),
          comments: caps.comments === true,
        },
        fields: (p.fields as unknown[]).map((f) => {
          if (!isRec(f) || !str(f.key)) throw bad(res);
          return {
            key: f.key,
            kind: f.kind === 'secret' ? 'secret' : 'config',
            required: f.required === true,
            generated: f.generated === true,
          };
        }),
      };
    });
  }

  async listInboxes(includeArchived: boolean): Promise<Inbox[]> {
    const res = await listInboxes(includeArchived ? { include_archived: true } : undefined);
    ensureStatus(res, 200);
    return items(res).map((i) => toInbox(res, i));
  }

  async getInbox(id: string): Promise<Inbox> {
    const res = await getInbox(id);
    ensureStatus(res, 200);
    return toInbox(res);
  }

  async createInbox(input: NewInbox): Promise<Inbox> {
    const res = await createInbox({
      provider: input.provider,
      name: input.name,
      config: input.config,
      credentials: input.credentials,
      reply_policy: input.replyPolicy,
      reopen_window_days: input.reopenWindowDays,
      sender_name_style: input.senderNameStyle,
      business_name: input.businessName,
      member_ids: input.memberIds,
    });
    ensureStatus(res, 201);
    return toInbox(res);
  }

  async updateInbox(id: string, changes: InboxChanges, version: number): Promise<Inbox> {
    const res = await updateInbox(id, {
      version,
      name: changes.name,
      reply_policy: changes.replyPolicy,
      reopen_window_days: changes.reopenWindowDays,
      sender_name_style: changes.senderNameStyle,
      business_name: changes.businessName,
      silence_alert_hours: changes.silenceAlertHours,
      auto_assign: changes.autoAssign,
      auto_assign_max_per_agent: changes.autoAssignMaxPerAgent,
      incoming_file_kinds: changes.incomingFileKinds,
      human_agent_tag: changes.humanAgentTag,
      comments_enabled: changes.commentsEnabled,
    });
    ensureStatus(res, 200);
    return toInbox(res);
  }

  async listMembers(id: string): Promise<InboxMember[]> {
    const res = await listInboxMembers(id);
    ensureStatus(res, 200);
    return toMembers(res);
  }

  async addMembers(id: string, userIds: string[]): Promise<InboxMember[]> {
    const res = await addInboxMembers(id, { user_ids: userIds });
    ensureStatus(res, 200);
    return toMembers(res);
  }

  async removeMember(id: string, userId: string): Promise<void> {
    ensureStatus(await removeInboxMember(id, userId), 204);
  }

  async updateMember(id: string, userId: string, autoAssign: boolean): Promise<InboxMember[]> {
    const res = await updateInboxMember(id, userId, { auto_assign: autoAssign });
    ensureStatus(res, 200);
    return toMembers(res);
  }

  async disconnect(id: string): Promise<void> {
    ensureStatus(await disconnectInbox(id), 204);
  }

  async reconnect(id: string, input: Reconnection): Promise<Inbox> {
    const res = await reconnectInbox(id, { config: input.config, credentials: input.credentials });
    ensureStatus(res, 200);
    return toInbox(res);
  }

  async replaceCredentials(id: string, credentials: Record<string, string>): Promise<Inbox> {
    const res = await replaceInboxCredentials(id, { credentials });
    ensureStatus(res, 200);
    return toInbox(res);
  }

  async registerWebhook(id: string): Promise<Inbox> {
    const res = await registerInboxWebhook(id);
    ensureStatus(res, 200);
    return toInbox(res);
  }

  async archive(id: string): Promise<void> {
    ensureStatus(await archiveInbox(id), 204);
  }

  async listEmailOAuthProviders(): Promise<EmailOAuthProvider[]> {
    const res = await listEmailOAuthProviders();
    ensureStatus(res, 200);
    if (!isRec(res.data) || !Array.isArray(res.data.providers)) throw bad(res);
    return (res.data.providers as unknown[]).filter(isEmailOAuthProvider);
  }

  async startEmailOAuth(provider: EmailOAuthProvider, inboxId?: string): Promise<string> {
    const res = await startEmailOAuth(provider, inboxId ? { inbox_id: inboxId } : {});
    ensureStatus(res, 200);
    if (!isRec(res.data) || !str(res.data.url)) throw bad(res);
    return res.data.url;
  }
}
