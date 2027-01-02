import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import { RateLimitedError, ReportTimeoutError } from '../domain/errors';
import {
  ASSISTANT_REASONS,
  type AssistantReason,
  type AssistantReport,
  type Card,
  type CountedBy,
  type DayRange,
  type Dimension,
  type Filters,
  GROUPS,
  type Group,
  type Live,
  type LiveAgent,
  type LiveTeam,
  METRICS,
  type MetricName,
  type Presence,
  type Row,
  type Series,
  type Summary,
  type Table,
  TONE_GROUPS,
  type ToneGroupName,
  type ToneReport,
} from '../domain/reports';
import type { ReportsApiPort } from '../ports/reports-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The reports page is lazy: the adapter calls customFetch with the contract's paths instead of
// the generated functions, so it stays in the page's chunk (ADR-0023).
const BASE = '/api/v1/reports';
const get = (path: string, params: URLSearchParams) =>
  customFetch<Res>(`${BASE}${path}${params.size ? `?${params}` : ''}`, { method: 'GET' });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const numOrNull = (v: unknown): number | null => (typeof v === 'number' ? v : null);
const metric = (v: unknown): MetricName =>
  (METRICS as readonly unknown[]).includes(v) ? (v as MetricName) : 'conversations_created';
const COUNTED = ['created', 'resolved', 'reopened', 'message', 'replied'] as const;
const counted = (v: unknown): CountedBy => ((COUNTED as readonly unknown[]).includes(v) ? (v as CountedBy) : 'created');
const PRESENCES = ['online', 'busy', 'offline'] as const;
const presence = (v: unknown): Presence =>
  (PRESENCES as readonly unknown[]).includes(v) ? (v as Presence) : 'offline';

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && typeof res.data.code === 'string' ? res.data.code : undefined;
  if (code === 'report_timeout') return new ReportTimeoutError();
  if (code === 'rate_limited' || res.status === 429) {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

async function read(path: string, params: URLSearchParams): Promise<unknown> {
  const res = await get(path, params);
  if (res.status !== 200) throw toError(res);
  if (!isRec(res.data)) throw new ApiError(res.status);
  return res.data;
}

function rangeParams(range: DayRange, business: boolean): URLSearchParams {
  const p = new URLSearchParams({ from: range.from, to: range.to });
  if (business) p.set('business_hours', 'true');
  return p;
}

function filterParams(range: DayRange, f: Filters): URLSearchParams {
  const p = rangeParams(range, f.business);
  if (f.agentId) p.set('agent_id', f.agentId);
  if (f.teamId) p.set('team_id', f.teamId);
  if (f.inboxId) p.set('inbox_id', f.inboxId);
  return p;
}

function liveParams(teamId?: string, inboxId?: string): URLSearchParams {
  const p = new URLSearchParams();
  if (teamId) p.set('team_id', teamId);
  if (inboxId) p.set('inbox_id', inboxId);
  return p;
}

function toRange(v: unknown): DayRange {
  const r = isRec(v) ? v : {};
  return { from: str(r.from), to: str(r.to) };
}

function toCards(v: unknown): Card[] {
  if (!Array.isArray(v)) return [];
  return v.filter(isRec).map((c) => ({
    metric: metric(c.metric),
    countedBy: counted(c.counted_by),
    count: num(c.count),
    average: numOrNull(c.average),
    median: numOrNull(c.median),
  }));
}

function toSummary(d: Rec): Summary {
  return {
    range: toRange(d.range),
    previousRange: toRange(d.previous_range),
    timeZone: str(d.time_zone),
    updatedAt: typeof d.updated_at === 'string' ? d.updated_at : null,
    current: toCards(d.current),
    previous: toCards(d.previous),
  };
}

export function toToneReport(d: Rec): ToneReport {
  const groups = Array.isArray(d.groups) ? d.groups.filter(isRec) : [];
  return {
    range: toRange(d.range),
    timeZone: str(d.time_zone),
    conversations: num(d.conversations),
    groups: groups
      .filter((x) => (TONE_GROUPS as readonly unknown[]).includes(x.tone))
      .map((x) => ({
        tone: x.tone as ToneGroupName,
        conversations: num(x.conversations),
        resolved: num(x.resolved),
        replySeconds: typeof x.reply_seconds === 'number' ? x.reply_seconds : null,
      })),
    priorityRaises: num(d.priority_raises),
  };
}

export function toAssistantReport(d: Rec): AssistantReport {
  const reasons = Array.isArray(d.reasons) ? d.reasons.filter(isRec) : [];
  return {
    range: toRange(d.range),
    timeZone: str(d.time_zone),
    attended: num(d.attended),
    handedOff: num(d.handed_off),
    reasons: reasons
      .filter((x) => (ASSISTANT_REASONS as readonly unknown[]).includes(x.reason))
      .map((x) => ({ reason: x.reason as AssistantReason, count: num(x.count) })),
    takenOver: num(d.taken_over),
    withoutHandoff: num(d.without_handoff),
  };
}

const items = (d: Rec): Rec[] => (Array.isArray(d.items) ? d.items.filter(isRec) : []);

/** The reports API over HTTP. */
export class HttpReportsApiAdapter implements ReportsApiPort {
  async live(teamId?: string, inboxId?: string): Promise<Live> {
    const d = (await read('/live', liveParams(teamId, inboxId))) as Rec;
    return {
      open: num(d.open),
      unattended: num(d.unattended),
      unassigned: num(d.unassigned),
      pending: num(d.pending),
      snoozed: num(d.snoozed),
    };
  }

  async liveAgents(teamId?: string, inboxId?: string): Promise<LiveAgent[]> {
    const d = (await read('/live/agents', liveParams(teamId, inboxId))) as Rec;
    return items(d).map((a) => ({
      userId: str(a.user_id),
      name: str(a.name),
      presence: presence(a.presence),
      open: num(a.open),
      unattended: num(a.unattended),
    }));
  }

  async liveTeams(inboxId?: string): Promise<LiveTeam[]> {
    const d = (await read('/live/teams', liveParams(undefined, inboxId))) as Rec;
    return items(d).map((t) => ({
      id: str(t.id),
      name: str(t.name),
      open: num(t.open),
      unattended: num(t.unattended),
      unassigned: num(t.unassigned),
    }));
  }

  async summary(range: DayRange, f: Filters): Promise<Summary> {
    return toSummary((await read('/summary', filterParams(range, f))) as Rec);
  }

  async series(range: DayRange, f: Filters, m: MetricName, group: Group): Promise<Series> {
    const p = filterParams(range, f);
    p.set('metric', m);
    p.set('group_by', group);
    const d = (await read('/series', p)) as Rec;
    const g = (GROUPS as readonly unknown[]).includes(d.group_by) ? (d.group_by as Group) : group;
    const points = Array.isArray(d.points) ? d.points.filter(isRec) : [];
    return {
      metric: metric(d.metric),
      group: g,
      points: points.map((x) => ({ start: str(x.start), count: num(x.count), average: numOrNull(x.average) })),
    };
  }

  async table(dimension: Dimension, range: DayRange, business: boolean): Promise<Table> {
    const d = (await read(`/${dimension}`, rangeParams(range, business))) as Rec;
    const rows: Row[] = (Array.isArray(d.rows) ? d.rows.filter(isRec) : []).map((r) => ({
      id: str(r.id),
      name: str(r.name),
      gone: r.gone === true,
      cards: toCards(r.cards),
    }));
    return { range: toRange(d.range), timeZone: str(d.time_zone), rows };
  }

  async me(range: DayRange, business: boolean): Promise<Summary> {
    return toSummary((await read('/me', rangeParams(range, business))) as Rec);
  }
  async tone(range: DayRange, teamId?: string, inboxId?: string): Promise<ToneReport> {
    const p = new URLSearchParams({ from: range.from, to: range.to });
    if (teamId) p.set('team_id', teamId);
    if (inboxId) p.set('inbox_id', inboxId);
    return toToneReport((await read('/tone', p)) as Rec);
  }
  async assistant(range: DayRange, teamId?: string, inboxId?: string): Promise<AssistantReport> {
    const p = new URLSearchParams({ from: range.from, to: range.to });
    if (teamId) p.set('team_id', teamId);
    if (inboxId) p.set('inbox_id', inboxId);
    return toAssistantReport((await read('/assistant', p)) as Rec);
  }
}
