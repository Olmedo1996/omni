import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import type { ActorType, AuditAction, AuditChange, AuditEntry, AuditFilter, AuditPage } from '../domain/audit';
import { filterQuery } from '../domain/audit';
import { AuditForbiddenError, AuditRateLimitedError } from '../domain/errors';
import type { AuditApiPort } from '../ports/audit-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The page is lazy: customFetch with the contract's paths keeps this out of the initial load
// (ADR-0023).
const get = (path: string) => customFetch<Res>(path, { method: 'GET' });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v ? v : null);

function toError(res: Res): Error {
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new AuditForbiddenError();
  if (res.status === 429) return new AuditRateLimitedError();
  return new ApiError(res.status);
}

const ACTORS: readonly ActorType[] = ['user', 'api_key', 'rule', 'assistant', 'system'];

export function toEntry(d: unknown): AuditEntry {
  const r = isRec(d) ? d : {};
  const changes: Record<string, AuditChange> = {};
  if (isRec(r.changes)) {
    for (const [k, v] of Object.entries(r.changes)) {
      if (!isRec(v)) continue;
      changes[k] = v.changed === true ? { changed: true } : { old: v.old, new: v.new };
    }
  }
  return {
    id: str(r.id),
    at: new Date(str(r.at)),
    actorType: ACTORS.includes(r.actor_type as ActorType) ? (r.actor_type as ActorType) : 'system',
    actorId: strOrNull(r.actor_id),
    actorLabel: str(r.actor_label),
    action: str(r.action),
    targetType: str(r.target_type),
    targetId: strOrNull(r.target_id),
    targetLabel: str(r.target_label),
    changes,
    ip: strOrNull(r.ip),
    userAgent: str(r.user_agent),
  };
}

export class HttpAuditApiAdapter implements AuditApiPort {
  async list(filter: AuditFilter, cursor?: string): Promise<AuditPage> {
    const q = filterQuery(filter);
    q.set('limit', '50');
    if (cursor) q.set('cursor', cursor);
    const res = await get(`/api/v1/audit-log?${q.toString()}`);
    if (res.status !== 200) throw toError(res);
    const d = isRec(res.data) ? res.data : {};
    return {
      items: Array.isArray(d.items) ? d.items.map(toEntry) : [],
      nextCursor: strOrNull(d.next_cursor),
    };
  }

  async actions(): Promise<AuditAction[]> {
    const res = await get('/api/v1/audit-log/actions');
    if (res.status !== 200) throw toError(res);
    const d = isRec(res.data) ? res.data : {};
    return (Array.isArray(d.items) ? d.items : [])
      .filter(isRec)
      .map((a) => ({ action: str(a.action), targetType: str(a.target_type) }));
  }

  // customFetch reads every answer as JSON, so the CSV goes through fetch: a GET needs no CSRF
  // token, and the session cookie goes with same-origin.
  async exportCsv(filter: AuditFilter): Promise<string> {
    const res = await fetch(`/api/v1/audit-log/export?${filterQuery(filter).toString()}`, {
      credentials: 'same-origin',
      headers: { Accept: 'text/csv' },
    });
    if (res.status !== 200) throw toError({ status: res.status, data: undefined, headers: res.headers });
    return res.text();
  }
}
