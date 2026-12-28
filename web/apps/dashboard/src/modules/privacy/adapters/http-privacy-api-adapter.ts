import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  PrivacyForbiddenError,
  PrivacyInvalidPatternError,
  PrivacyRateLimitedError,
  PrivacyVersionConflictError,
} from '../domain/errors';
import {
  BUILTIN_RULES,
  type BuiltinRule,
  type CustomRule,
  type PrivacySettings,
  type TestResult,
} from '../domain/privacy';
import type { PrivacyApiPort } from '../ports/privacy-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');

// The page is lazy: customFetch with the contract's paths keeps this out of the initial load
// (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' } }),
  });

function toError(res: Res): Error {
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new PrivacyForbiddenError();
  if (res.status === 409) return new PrivacyVersionConflictError();
  if (res.status === 429) return new PrivacyRateLimitedError();
  if (res.status === 422 && isRec(res.data) && Array.isArray(res.data.errors)) {
    for (const e of res.data.errors) {
      const m = isRec(e) ? /^custom\.(\d+)\.pattern$/.exec(str(e.field)) : null;
      if (m) return new PrivacyInvalidPatternError(Number(m[1]));
    }
  }
  return new ApiError(res.status);
}

export function toSettings(d: unknown): PrivacySettings {
  const r = isRec(d) ? d : {};
  const rules = Array.isArray(r.rules)
    ? (r.rules.filter((x) => (BUILTIN_RULES as readonly unknown[]).includes(x)) as BuiltinRule[])
    : [];
  const custom: CustomRule[] = Array.isArray(r.custom)
    ? r.custom.filter(isRec).map((c) => ({ id: str(c.id), name: str(c.name), pattern: str(c.pattern) }))
    : [];
  return { rules, custom, version: typeof r.version === 'number' ? r.version : 0 };
}

const wireCustom = (custom: CustomRule[]) =>
  custom.map((c) => ({ ...(c.id ? { id: c.id } : {}), name: c.name.trim(), pattern: c.pattern }));

export class HttpPrivacyApiAdapter implements PrivacyApiPort {
  async get(): Promise<PrivacySettings> {
    const res = await call('/api/v1/privacy/settings', 'GET');
    if (res.status !== 200) throw toError(res);
    return toSettings(res.data);
  }

  async save(s: PrivacySettings): Promise<PrivacySettings> {
    const res = await call('/api/v1/privacy/settings', 'PUT', {
      rules: s.rules,
      custom: wireCustom(s.custom),
      version: s.version,
    });
    if (res.status !== 200) throw toError(res);
    return toSettings(res.data);
  }

  async test(text: string, rules: BuiltinRule[], custom: CustomRule[]): Promise<TestResult> {
    const res = await call('/api/v1/privacy/test', 'POST', { text, rules, custom: wireCustom(custom) });
    if (res.status !== 200) throw toError(res);
    const r = isRec(res.data) ? res.data : {};
    return { text: str(r.text), found: Array.isArray(r.found) ? r.found.map(str) : [] };
  }
}
