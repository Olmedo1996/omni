import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import type { ApiKey, KeyState, NewKey } from '../domain/apikeys';
import { ForbiddenError, LimitReachedError, NameTakenError, NotFoundError, ValidationError } from '../domain/errors';
import type { ApiKeysApiPort } from '../ports/apikeys-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The settings page is lazy: customFetch with the contract's paths keeps this out of the
// initial load (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const date = (v: unknown): Date | null => (typeof v === 'string' && v ? new Date(v) : null);

function toError(res: Res): Error {
  const code = isRec(res.data) ? res.data.code : undefined;
  if (code === 'validation_failed') {
    const errs = isRec(res.data) && Array.isArray(res.data.errors) ? res.data.errors : [];
    return new ValidationError(errs.filter(isRec).map((e) => ({ field: str(e.field), code: str(e.code) })));
  }
  if (code === 'name_taken') return new NameTakenError();
  if (code === 'limit_reached') return new LimitReachedError();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new ForbiddenError();
  if (res.status === 404) return new NotFoundError();
  return new ApiError(res.status);
}

const STATES: readonly KeyState[] = ['active', 'expired', 'revoked'];

export function toKey(d: unknown): ApiKey {
  const r = isRec(d) ? d : {};
  return {
    id: str(r.id),
    name: str(r.name),
    hint: str(r.hint),
    readOnly: r.read_only === true,
    expiresAt: date(r.expires_at),
    createdByName: str(r.created_by_name),
    createdAt: date(r.created_at) ?? new Date(0),
    lastUsedAt: date(r.last_used_at),
    revokedAt: date(r.revoked_at),
    state: STATES.includes(r.state as KeyState) ? (r.state as KeyState) : 'active',
  };
}

export class HttpApiKeysApiAdapter implements ApiKeysApiPort {
  async list() {
    const res = await call('/api/v1/api-keys', 'GET');
    if (res.status !== 200) throw toError(res);
    const items = isRec(res.data) && Array.isArray(res.data.items) ? res.data.items : [];
    return items.map(toKey);
  }

  async create(k: NewKey) {
    const res = await call('/api/v1/api-keys', 'POST', {
      name: k.name.trim(),
      read_only: k.readOnly,
      expires_in_days: k.expiresInDays,
    });
    if (res.status !== 201) throw toError(res);
    const d = isRec(res.data) ? res.data : {};
    return { key: toKey(d.key), secret: str(d.secret) };
  }

  async revoke(id: string) {
    const res = await call(`/api/v1/api-keys/${id}`, 'DELETE');
    if (res.status !== 204) throw toError(res);
  }
}
