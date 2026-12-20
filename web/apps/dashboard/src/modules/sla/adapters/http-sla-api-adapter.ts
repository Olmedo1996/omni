import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  ConversationResolvedError,
  type FieldError,
  ForbiddenError,
  NameTakenError,
  NotFoundError,
  PolicyArchivedError,
  RateLimitedError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import {
  type DayRange,
  type Miss,
  type Policy,
  type PolicyFields,
  type ReportFilters,
  type RunningSla,
  type RunningTarget,
  type SlaReport,
  TARGET_KINDS,
  type TargetKind,
  type TargetStatus,
} from '../domain/sla';
import type { SlaApiPort } from '../ports/sla-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The SLA screens are lazy: the adapter calls customFetch with the contract's paths instead of
// the generated functions, so it stays in their chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const numOrNull = (v: unknown): number | null => (typeof v === 'number' ? v : null);
const dateOrNull = (v: unknown): Date | null => (typeof v === 'string' && v !== '' ? new Date(v) : null);
const STATUSES: readonly TargetStatus[] = ['running', 'paused', 'hit', 'missed'];
const kind = (v: unknown): TargetKind =>
  (TARGET_KINDS as readonly unknown[]).includes(v) ? (v as TargetKind) : 'first_response';

const CODES: Record<string, () => Error> = {
  name_taken: () => new NameTakenError(),
  version_conflict: () => new VersionConflictError(),
  policy_archived: () => new PolicyArchivedError(),
  conversation_resolved: () => new ConversationResolvedError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
};

function fieldList(res: Res): FieldError[] {
  const errs = isRec(res.data) && Array.isArray(res.data.errors) ? res.data.errors : [];
  return errs.filter(isRec).map((e) => ({ field: str(e.field), code: str(e.code) }));
}

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && typeof res.data.code === 'string' ? res.data.code : undefined;
  if (code === 'validation_failed' || code === 'invalid_targets') return new ValidationError(fieldList(res));
  if (code === 'rate_limited' || res.status === 429) {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new ForbiddenError();
  if (res.status === 404) return new NotFoundError();
  return new ApiError(res.status);
}

function ensure(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

export function toPolicy(p: unknown): Policy {
  const r = isRec(p) ? p : {};
  return {
    id: str(r.id),
    name: str(r.name),
    description: str(r.description),
    targets: {
      firstResponse: numOrNull(r.first_response_seconds),
      nextResponse: numOrNull(r.next_response_seconds),
      resolution: numOrNull(r.resolution_seconds),
    },
    businessHours: r.business_hours === true,
    version: num(r.version),
    archivedAt: dateOrNull(r.archived_at),
  };
}

function target(t: unknown): RunningTarget {
  const r = isRec(t) ? t : {};
  return {
    status: (STATUSES as readonly unknown[]).includes(r.status) ? (r.status as TargetStatus) : null,
    dueAt: dateOrNull(r.due_at),
  };
}

export function toRunning(s: unknown): RunningSla {
  const r = isRec(s) ? s : {};
  return {
    policyId: str(r.policy_id),
    policyName: str(r.policy_name),
    startedAt: new Date(str(r.started_at)),
    firstResponse: target(r.first_response),
    nextResponse: target(r.next_response),
    resolution: target(r.resolution),
  };
}

function toMiss(m: unknown): Miss {
  const r = isRec(m) ? m : {};
  return {
    kind: kind(r.kind),
    missedAt: new Date(str(r.missed_at)),
    dueAt: new Date(str(r.due_at)),
    conversationId: str(r.conversation_id),
    conversationNumber: num(r.conversation_number),
    policyId: str(r.policy_id),
    policyName: str(r.policy_name),
    contactName: str(r.contact_name),
  };
}

const body = (f: PolicyFields, version?: number) => ({
  name: f.name.trim(),
  description: f.description.trim(),
  first_response_seconds: f.targets.firstResponse,
  next_response_seconds: f.targets.nextResponse,
  resolution_seconds: f.targets.resolution,
  business_hours: f.businessHours,
  ...(version === undefined ? {} : { version }),
});

export class HttpSlaApiAdapter implements SlaApiPort {
  async listPolicies(archived: boolean): Promise<Policy[]> {
    const res = await call(`/api/v1/sla-policies${archived ? '?archived=true' : ''}`, 'GET');
    ensure(res, 200);
    const items = isRec(res.data) && Array.isArray(res.data.items) ? res.data.items : [];
    return items.map(toPolicy);
  }

  async createPolicy(fields: PolicyFields): Promise<Policy> {
    const res = await call('/api/v1/sla-policies', 'POST', body(fields));
    ensure(res, 201);
    return toPolicy(res.data);
  }

  async updatePolicy(id: string, version: number, fields: PolicyFields): Promise<Policy> {
    const res = await call(`/api/v1/sla-policies/${encodeURIComponent(id)}`, 'PATCH', body(fields, version));
    ensure(res, 200);
    return toPolicy(res.data);
  }

  async setArchived(id: string, archived: boolean): Promise<Policy> {
    const res = await call(
      `/api/v1/sla-policies/${encodeURIComponent(id)}/${archived ? 'archive' : 'restore'}`,
      'POST',
    );
    ensure(res, 200);
    return toPolicy(res.data);
  }

  async apply(conversationId: string, policyId: string): Promise<RunningSla> {
    const res = await call(`/api/v1/conversations/${encodeURIComponent(conversationId)}/sla`, 'PUT', {
      policy_id: policyId,
    });
    ensure(res, 200);
    return toRunning(res.data);
  }

  async remove(conversationId: string): Promise<void> {
    const res = await call(`/api/v1/conversations/${encodeURIComponent(conversationId)}/sla`, 'DELETE');
    ensure(res, 204);
  }

  async report(range: DayRange, f: ReportFilters): Promise<SlaReport> {
    const p = new URLSearchParams({ from: range.from, to: range.to });
    if (f.policyId) p.set('policy_id', f.policyId);
    if (f.inboxId) p.set('inbox_id', f.inboxId);
    if (f.teamId) p.set('team_id', f.teamId);
    if (f.agentId) p.set('agent_id', f.agentId);
    const res = await call(`/api/v1/reports/sla?${p}`, 'GET');
    ensure(res, 200);
    const r = isRec(res.data) ? res.data : {};
    return {
      cycles: num(r.cycles),
      hit: num(r.hit),
      missed: num(r.missed),
      conversations: num(r.conversations),
      misses: num(r.misses),
      items: Array.isArray(r.items) ? r.items.map(toMiss) : [],
    };
  }
}
