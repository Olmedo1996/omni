import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type DayRange,
  isRating,
  type PublicSurvey,
  type Rating,
  type Report,
  type ReportFilters,
  type Response,
  type ResponseLine,
  type ResponsePage,
  type Settings,
  type Survey,
  TAG_RULES,
  type TagRule,
} from '../domain/csat';
import {
  ClosedError,
  type FieldError,
  ForbiddenError,
  NotFoundError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import type { CsatApiPort } from '../ports/csat-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The survey screens are lazy: the adapter calls customFetch with the contract's paths instead
// of the generated functions, so it stays in their chunk (ADR-0023).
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
const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);
const rating = (v: unknown): Rating => (isRating(v) ? v : 3);

const CODES: Record<string, () => Error> = {
  version_conflict: () => new VersionConflictError(),
  survey_closed: () => new ClosedError(),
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
  if (code === 'validation_failed') return new ValidationError(fieldList(res));
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new ForbiddenError();
  if (res.status === 404) return new NotFoundError();
  if (res.status === 410) return new ClosedError();
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>): Promise<Res> {
  const res = await p;
  if (res.status !== 200) throw toError(res);
  return res;
}

export function toSettings(d: unknown): Settings {
  const r = isRec(d) ? d : {};
  return {
    enabled: r.enabled === true,
    message: str(r.message),
    windowDays: num(r.window_days) || 7,
    tagRule: (TAG_RULES as readonly unknown[]).includes(r.tag_rule) ? (r.tag_rule as TagRule) : 'none',
    tags: Array.isArray(r.tags) ? r.tags.filter((t): t is string => typeof t === 'string') : [],
    version: num(r.version),
  };
}

function toResponse(d: unknown): Response | null {
  if (!isRec(d)) return null;
  return {
    rating: rating(d.rating),
    comment: str(d.comment),
    createdAt: new Date(str(d.created_at)),
    updatedAt: new Date(str(d.updated_at)),
  };
}

export function toReport(d: unknown): Report {
  const r = isRec(d) ? d : {};
  const by = Array.isArray(r.by_rating) ? r.by_rating.map(num) : [];
  return {
    sent: num(r.sent),
    responses: num(r.responses),
    satisfied: num(r.satisfied),
    score: numOrNull(r.score),
    responseRate: numOrNull(r.response_rate),
    byRating: [0, 1, 2, 3, 4].map((i) => by[i] ?? 0),
  };
}

function toLine(d: unknown): ResponseLine {
  const r = isRec(d) ? d : {};
  return {
    surveyId: str(r.survey_id),
    conversationId: str(r.conversation_id),
    conversationNumber: num(r.conversation_number),
    contactName: str(r.contact_name),
    assigneeId: strOrNull(r.assignee_id),
    sentAt: new Date(str(r.sent_at)),
    rating: rating(r.rating),
    comment: str(r.comment),
    respondedAt: new Date(str(r.responded_at)),
  };
}

function toPublic(d: unknown): PublicSurvey {
  const r = isRec(d) ? d : {};
  return {
    company: str(r.company),
    open: r.open === true,
    expiresAt: new Date(str(r.expires_at)),
    response: toResponse(r.response),
  };
}

function query(range: DayRange, f: ReportFilters & { rating?: Rating }, extra: Record<string, string> = {}): string {
  const q = new URLSearchParams({ from: range.from, to: range.to, ...extra });
  if (f.inboxId) q.set('inbox_id', f.inboxId);
  if (f.teamId) q.set('team_id', f.teamId);
  if (f.agentId) q.set('agent_id', f.agentId);
  if (f.rating) q.set('rating', String(f.rating));
  return q.toString();
}

export class HttpCsatApiAdapter implements CsatApiPort {
  async settings(inboxId: string) {
    return toSettings((await ok(call(`/api/v1/inboxes/${inboxId}/csat`, 'GET'))).data);
  }

  async saveSettings(inboxId: string, s: Settings) {
    const body = {
      enabled: s.enabled,
      message: s.message.trim(),
      window_days: s.windowDays,
      tag_rule: s.tagRule,
      tags: s.tagRule === 'none' ? [] : s.tags,
      version: s.version,
    };
    return toSettings((await ok(call(`/api/v1/inboxes/${inboxId}/csat`, 'PUT', body))).data);
  }

  async conversationSurveys(conversationId: string): Promise<Survey[]> {
    const d = (await ok(call(`/api/v1/conversations/${conversationId}/csat`, 'GET'))).data;
    const items = isRec(d) && Array.isArray(d.items) ? d.items : [];
    return items.filter(isRec).map((s) => ({
      id: str(s.id),
      sentAt: new Date(str(s.sent_at)),
      expiresAt: new Date(str(s.expires_at)),
      assigneeId: strOrNull(s.assignee_id),
      response: toResponse(s.response),
    }));
  }

  async report(range: DayRange, filters: ReportFilters) {
    return toReport((await ok(call(`/api/v1/reports/csat?${query(range, filters)}`, 'GET'))).data);
  }

  async myReport(range: DayRange) {
    return toReport((await ok(call(`/api/v1/reports/csat/me?${query(range, {})}`, 'GET'))).data);
  }

  async responses(range: DayRange, filters: ReportFilters & { rating?: Rating }, cursor?: string, limit = 50) {
    const extra: Record<string, string> = { limit: String(limit) };
    if (cursor) extra.cursor = cursor;
    const d = (await ok(call(`/api/v1/reports/csat/responses?${query(range, filters, extra)}`, 'GET'))).data;
    const items = isRec(d) && Array.isArray(d.items) ? d.items : [];
    return { items: items.map(toLine), nextCursor: isRec(d) ? strOrNull(d.next_cursor) : null } satisfies ResponsePage;
  }

  async publicSurvey(token: string) {
    return toPublic((await ok(call(`/api/public/v1/surveys/${encodeURIComponent(token)}`, 'GET'))).data);
  }

  async answer(token: string, r: Rating, comment: string) {
    const body = { rating: r, comment: comment.trim() };
    return toPublic((await ok(call(`/api/public/v1/surveys/${encodeURIComponent(token)}`, 'PUT', body))).data);
  }
}
