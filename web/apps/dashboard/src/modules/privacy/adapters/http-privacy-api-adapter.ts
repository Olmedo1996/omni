import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  PrivacyForbiddenError,
  PrivacyInvalidPatternError,
  PrivacyRateLimitedError,
  PrivacyRetentionInvalidError,
  PrivacyReviewRunningError,
  PrivacyVersionConflictError,
} from '../domain/errors';
import {
  BUILTIN_RULES,
  type BuiltinRule,
  type CustomRule,
  type HistoryReview,
  type PrivacySettings,
  REVIEW_STAGES,
  type Retention,
  type RetentionInput,
  type ReviewStage,
  type ReviewStatus,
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
  if (res.status === 409) {
    const code = isRec(res.data) ? str(res.data.code) : '';
    return code === 'review_running' ? new PrivacyReviewRunningError() : new PrivacyVersionConflictError();
  }
  if (res.status === 429) return new PrivacyRateLimitedError();
  if (res.status === 422 && isRec(res.data) && ['out_of_range', 'invalid_tag'].includes(str(res.data.code))) {
    return new PrivacyRetentionInvalidError();
  }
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

const num = (v: unknown): number => (typeof v === 'number' ? v : 0);

export function toReview(d: unknown): HistoryReview {
  const r = isRec(d) ? d : {};
  const stage = (REVIEW_STAGES as readonly unknown[]).includes(r.stage) ? (r.stage as ReviewStage) : 'messages';
  const status: ReviewStatus = r.status === 'done' || r.status === 'failed' ? r.status : 'running';
  return {
    id: str(r.id),
    status,
    stage,
    scanned: num(r.scanned),
    changed: num(r.changed),
    changedOther: num(r.changed_other),
    createdAt: str(r.created_at),
    finishedAt: typeof r.finished_at === 'string' ? r.finished_at : null,
  };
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

  async latestReview(): Promise<HistoryReview | null> {
    const res = await call('/api/v1/privacy/history-review', 'GET');
    if (res.status !== 200) throw toError(res);
    return isRec(res.data) && isRec(res.data.review) ? toReview(res.data.review) : null;
  }

  async startReview(): Promise<HistoryReview> {
    const res = await call('/api/v1/privacy/history-review', 'POST');
    if (res.status !== 202) throw toError(res);
    return toReview(res.data);
  }

  async retention(): Promise<Retention> {
    const res = await call('/api/v1/privacy/retention', 'GET');
    if (res.status !== 200) throw toError(res);
    return toRetention(res.data);
  }

  async saveRetention(r: RetentionInput): Promise<Retention> {
    const res = await call('/api/v1/privacy/retention', 'PUT', retentionBody(r));
    if (res.status !== 200) throw toError(res);
    return toRetention(res.data);
  }

  async previewRetention(r: RetentionInput): Promise<{ conversations: number; files: number }> {
    const res = await call('/api/v1/privacy/retention/preview', 'POST', retentionBody(r));
    if (res.status !== 200) throw toError(res);
    const d = isRec(res.data) ? res.data : {};
    return { conversations: num(d.conversations), files: num(d.files) };
  }
}

const daysOf = (v: unknown): number | null => (typeof v === 'number' && v > 0 ? v : null);

export function toRetention(d: unknown): Retention {
  const r = isRec(d) ? d : {};
  const at = str(r.last_run_at);
  return {
    conversationDays: daysOf(r.conversations_days),
    fileDays: daysOf(r.files_days),
    keepTag: str(r.keep_tag),
    version: num(r.version),
    lastRunAt: at ? new Date(at) : null,
    lastConversations: num(r.last_conversations),
    lastFiles: num(r.last_files),
  };
}

const retentionBody = (r: RetentionInput) => ({
  conversations_days: r.conversationDays,
  files_days: r.fileDays,
  keep_tag: r.keepTag.trim(),
  version: r.version,
});
