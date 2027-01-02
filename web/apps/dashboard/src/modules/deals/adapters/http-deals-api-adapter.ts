import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import type {
  Board,
  BoardColumn,
  Deal,
  DealChanges,
  DealDraft,
  DealEvent,
  DealEventKind,
  DealMove,
  DealPage,
  Pipeline,
  PipelineReport,
  ReportDays,
  Stage,
  StageDraft,
  StageKind,
} from '../domain/deal';
import {
  DealConflictError,
  DealForbiddenError,
  DealNotFoundError,
  DealValidationError,
  StageNotEmptyError,
} from '../domain/errors';
import type { DealsApiPort } from '../ports/deals-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The pipeline screens are lazy: customFetch with the contract's paths keeps this adapter in
// their chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null && !Array.isArray(d);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);
const dateOrNull = (v: unknown): Date | null => (typeof v === 'string' && v ? new Date(v) : null);
const items = (d: unknown): unknown[] => (isRec(d) && Array.isArray(d.items) ? d.items : []);

const KINDS: readonly StageKind[] = ['open', 'won', 'lost'];
const kind = (v: unknown): StageKind => KINDS.find((k) => k === v) ?? 'open';
const EVENT_KINDS: readonly DealEventKind[] = ['created', 'moved', 'won', 'lost', 'reopened'];

export function toError(res: Res): Error {
  const d = isRec(res.data) ? res.data : {};
  const code = str(d.code);
  if (code === 'validation_failed') {
    const errs = Array.isArray(d.errors) ? d.errors.filter(isRec) : [];
    return new DealValidationError(errs.map((e) => ({ field: str(e.field), code: str(e.code) })));
  }
  if (code === 'version_conflict') return new DealConflictError();
  if (code === 'stage_not_empty') return new StageNotEmptyError();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new DealForbiddenError();
  if (res.status === 404 || code === 'pipeline_archived') return new DealNotFoundError();
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>, status = 200): Promise<Res> {
  const res = await p;
  if (res.status !== status) throw toError(res);
  return res;
}

function toStage(v: unknown): Stage {
  const r = isRec(v) ? v : {};
  return {
    id: str(r.id),
    name: str(r.name),
    kind: kind(r.kind),
    probability: num(r.probability),
    position: num(r.position),
  };
}

export function toPipeline(v: unknown): Pipeline {
  const r = isRec(v) ? v : {};
  return {
    id: str(r.id),
    name: str(r.name),
    currency: str(r.currency) || 'USD',
    isDefault: r.is_default === true,
    archived: r.archived === true,
    version: num(r.version),
    stages: Array.isArray(r.stages) ? r.stages.map(toStage) : [],
  };
}

export function toDeal(v: unknown): Deal {
  const r = isRec(v) ? v : {};
  return {
    id: str(r.id),
    pipelineId: str(r.pipeline_id),
    stageId: str(r.stage_id),
    title: str(r.title),
    contactId: str(r.contact_id),
    contactName: str(r.contact_name),
    conversationId: strOrNull(r.conversation_id),
    ownerId: strOrNull(r.owner_id),
    ownerName: str(r.owner_name),
    amountCents: num(r.amount_cents),
    expectedCloseOn: strOrNull(r.expected_close_on),
    notes: str(r.notes),
    status: kind(r.status),
    lostReason: strOrNull(r.lost_reason),
    closedAt: dateOrNull(r.closed_at),
    version: num(r.version),
    createdAt: dateOrNull(r.created_at) ?? new Date(0),
    updatedAt: dateOrNull(r.updated_at) ?? new Date(0),
  };
}

function toColumn(v: unknown): BoardColumn {
  const r = isRec(v) ? v : {};
  return {
    stage: toStage(r.stage),
    count: num(r.count),
    amountCents: num(r.amount_cents),
    weightedCents: num(r.weighted_cents),
    deals: Array.isArray(r.deals) ? r.deals.map(toDeal) : [],
    more: r.more === true,
  };
}

function toEvent(v: unknown): DealEvent {
  const r = isRec(v) ? v : {};
  return {
    id: str(r.id),
    kind: EVENT_KINDS.find((k) => k === r.kind) ?? 'moved',
    fromStage: strOrNull(r.from_stage),
    toStage: strOrNull(r.to_stage),
    actorName: str(r.actor_name),
    at: dateOrNull(r.at) ?? new Date(0),
  };
}

const stageBody = (s: StageDraft) => ({
  ...(s.id ? { id: s.id } : {}),
  name: s.name.trim(),
  kind: s.kind,
  ...(s.kind === 'open' ? { probability: s.probability } : {}),
});

const boardQuery = (mine: boolean, q: string) => {
  const p = new URLSearchParams();
  if (mine) p.set('mine', 'true');
  if (q.trim()) p.set('q', q.trim());
  return p;
};

export class HttpDealsApiAdapter implements DealsApiPort {
  async pipelines(archived = false): Promise<Pipeline[]> {
    const d = (await ok(call(`/api/v1/pipelines${archived ? '?archived=true' : ''}`, 'GET'))).data;
    return items(d).map(toPipeline);
  }

  async createPipeline(name: string, currency: string): Promise<Pipeline> {
    return toPipeline((await ok(call('/api/v1/pipelines', 'POST', { name: name.trim(), currency }), 201)).data);
  }

  async updatePipeline(id: string, name: string, currency: string, archived: boolean, version: number) {
    const body = { name: name.trim(), currency, archived, version };
    return toPipeline((await ok(call(`/api/v1/pipelines/${id}`, 'PUT', body))).data);
  }

  async setStages(id: string, stages: StageDraft[], version: number): Promise<Pipeline> {
    const body = { stages: stages.map(stageBody), version };
    return toPipeline((await ok(call(`/api/v1/pipelines/${id}/stages`, 'PUT', body))).data);
  }

  async board(pipelineId: string, mine: boolean, q: string): Promise<Board> {
    const p = boardQuery(mine, q).toString();
    const d = (await ok(call(`/api/v1/pipelines/${pipelineId}/board${p ? `?${p}` : ''}`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    return { pipeline: toPipeline(r.pipeline), columns: Array.isArray(r.columns) ? r.columns.map(toColumn) : [] };
  }

  async report(pipelineId: string, days: ReportDays): Promise<PipelineReport> {
    const d = (await ok(call(`/api/v1/pipelines/${pipelineId}/report?days=${days}`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    const list = (v: unknown): Rec[] => (Array.isArray(v) ? v.filter(isRec) : []);
    return {
      pipelineId: str(r.pipeline_id),
      currency: str(r.currency),
      days: num(r.days),
      created: num(r.created),
      won: num(r.won),
      wonAmount: num(r.won_amount_cents),
      lost: num(r.lost),
      lostAmount: num(r.lost_amount_cents),
      wonDays: num(r.won_days),
      winRate: typeof r.win_rate === 'number' ? r.win_rate : null,
      stages: list(r.stages).map((s) => ({
        stageId: str(s.stage_id),
        name: str(s.name),
        reached: num(s.reached),
        openCount: num(s.open_count),
        openAmount: num(s.open_amount_cents),
      })),
      lostReasons: list(r.lost_reasons).map((l) => ({ reason: str(l.reason), count: num(l.count) })),
      owners: list(r.owners).map((o) => ({
        ownerId: strOrNull(o.owner_id),
        won: num(o.won),
        wonAmount: num(o.won_amount_cents),
        open: num(o.open),
        openAmount: num(o.open_amount_cents),
      })),
    };
  }

  async stageDeals(stageId: string, mine: boolean, q: string, cursor: string): Promise<DealPage> {
    const p = boardQuery(mine, q);
    p.set('limit', '50');
    if (cursor) p.set('cursor', cursor);
    const d = (await ok(call(`/api/v1/stages/${stageId}/deals?${p.toString()}`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    return { items: items(d).map(toDeal), nextCursor: strOrNull(r.next_cursor) };
  }

  async create(d: DealDraft): Promise<Deal> {
    const body = {
      title: d.title.trim(),
      contact_id: d.contactId,
      ...(d.pipelineId ? { pipeline_id: d.pipelineId } : {}),
      ...(d.stageId ? { stage_id: d.stageId } : {}),
      ...(d.conversationId ? { conversation_id: d.conversationId } : {}),
      ...(d.ownerId ? { owner_id: d.ownerId } : {}),
      amount_cents: d.amountCents,
      expected_close_on: d.expectedCloseOn,
      notes: d.notes,
    };
    return toDeal((await ok(call('/api/v1/deals', 'POST', body), 201)).data);
  }

  async get(id: string): Promise<Deal> {
    return toDeal((await ok(call(`/api/v1/deals/${id}`, 'GET'))).data);
  }

  async update(id: string, c: DealChanges, version: number): Promise<Deal> {
    const body = {
      title: c.title.trim(),
      amount_cents: c.amountCents,
      expected_close_on: c.expectedCloseOn,
      notes: c.notes,
      owner_id: c.ownerId,
      version,
    };
    return toDeal((await ok(call(`/api/v1/deals/${id}`, 'PUT', body))).data);
  }

  async move(id: string, m: DealMove, version: number): Promise<Deal> {
    const body = {
      stage_id: m.stageId,
      ...(m.beforeId ? { before_id: m.beforeId } : {}),
      ...(m.afterId ? { after_id: m.afterId } : {}),
      ...(m.lostReason ? { lost_reason: m.lostReason } : {}),
      version,
    };
    return toDeal((await ok(call(`/api/v1/deals/${id}/move`, 'POST', body))).data);
  }

  async remove(id: string, version: number): Promise<void> {
    await ok(call(`/api/v1/deals/${id}?version=${version}`, 'DELETE'), 204);
  }

  async events(id: string): Promise<DealEvent[]> {
    return items((await ok(call(`/api/v1/deals/${id}/events`, 'GET'))).data).map(toEvent);
  }

  async ofContact(contactId: string): Promise<Deal[]> {
    return items((await ok(call(`/api/v1/contacts/${contactId}/deals`, 'GET'))).data).map(toDeal);
  }

  async ofConversation(conversationId: string): Promise<Deal[]> {
    return items((await ok(call(`/api/v1/conversations/${conversationId}/deals`, 'GET'))).data).map(toDeal);
  }
}
