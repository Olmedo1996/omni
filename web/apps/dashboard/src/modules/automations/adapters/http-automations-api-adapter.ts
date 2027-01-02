import { customFetch } from '@omni/api-client/custom-fetch';
import type {
  AutomationAction as ActionDto,
  InboxAutoReplies as AutoRepliesDto,
  AutomationConditions as ConditionsDto,
  AutomationRuleFields as FieldsDto,
  UpdateAutomationRuleRequest,
} from '@omni/api-client/schemas';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  ACTION_TYPES,
  type Action,
  type ActionOptions,
  type ActionResult,
  type ActionType,
  type AutomationEvent,
  type AutoReplies,
  CONDITION_FIELDS,
  type Condition,
  type ConditionField,
  type Conditions,
  type Day,
  EVENTS,
  eventWaits,
  type Group,
  OPERATORS,
  type Operator,
  OUTCOMES,
  type Outcome,
  PRIORITIES,
  type Priority,
  type Rule,
  type RuleFields,
  type Run,
  type RunsPage,
  type TestResult,
} from '../domain/automation';
import {
  type FieldError,
  ForbiddenError,
  InvalidOrderError,
  LimitReachedError,
  NameTakenError,
  NotFoundError,
  RateLimitedError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import type { AutomationsApiPort, StageChoice } from '../ports/automations-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The generated functions live in one module that the first screen already loads, so each one an
// adapter imports adds to the initial bundle (ADR-0023). These screens are for admins only: the
// adapter calls customFetch with the contract's paths instead, and stays in its lazy chunk.
const BASE = '/api/v1/automations';
const call = (url: string, method = 'GET', body?: unknown) =>
  customFetch<Res>(url, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });
const createAutomation = (b: FieldsDto) => call(BASE, 'POST', b);
const listAutomations = () => call(BASE);
const updateAutomation = (id: string, b: UpdateAutomationRuleRequest) => call(`${BASE}/${id}`, 'PUT', b);
const setAutomationActive = (id: string, b: { active: boolean }) => call(`${BASE}/${id}/active`, 'PATCH', b);
const cloneAutomation = (id: string, b: { prefix: string }) => call(`${BASE}/${id}/clone`, 'POST', b);
const deleteAutomation = (id: string) => call(`${BASE}/${id}`, 'DELETE');
const reorderAutomations = (b: { ids: string[] }) => call(`${BASE}/order`, 'PUT', b);
const testAutomation = (b: FieldsDto) => call(`${BASE}/test`, 'POST', b);
const listAutomationRuns = (id: string, p: { limit: number; cursor?: string }) =>
  call(
    `${BASE}/${id}/runs?${new URLSearchParams({ limit: String(p.limit), ...(p.cursor ? { cursor: p.cursor } : {}) })}`,
  );
const getInboxAutoReplies = (id: string) => call(`/api/v1/inboxes/${id}/auto-replies`);
const saveInboxAutoReplies = (id: string, b: AutoRepliesDto) => call(`/api/v1/inboxes/${id}/auto-replies`, 'PUT', b);

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number';
const bad = (res: Res) => new ApiError(res.status);
const oneOf = <T extends string>(list: readonly T[], v: unknown): v is T =>
  str(v) && (list as readonly string[]).includes(v);

const CODES: Record<string, () => Error> = {
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
  automation_name_taken: () => new NameTakenError(),
  version_conflict: () => new VersionConflictError(),
  limit_reached: () => new LimitReachedError(),
  invalid_order: () => new InvalidOrderError(),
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

function toCondition(res: Res, c: unknown): Condition {
  if (!isRec(c) || !oneOf<ConditionField>(CONDITION_FIELDS, c.field) || !oneOf<Operator>(OPERATORS, c.op))
    throw bad(res);
  return { field: c.field, op: c.op, values: Array.isArray(c.values) ? c.values.filter(str) : [] };
}

function toGroup(res: Res, g: unknown): Group {
  if (!isRec(g) || (g.match !== 'all' && g.match !== 'any') || !Array.isArray(g.conditions)) throw bad(res);
  return { match: g.match, conditions: (g.conditions as unknown[]).map((c) => toCondition(res, c)) };
}

function toConditions(res: Res, c: unknown): Conditions {
  const root = toGroup(res, c);
  const groups = isRec(c) && Array.isArray(c.groups) ? (c.groups as unknown[]).map((g) => toGroup(res, g)) : [];
  return { ...root, groups };
}

function toAction(res: Res, a: unknown): Action {
  if (!isRec(a) || !oneOf<ActionType>(ACTION_TYPES, a.type)) throw bad(res);
  const out: Action = { type: a.type };
  if (str(a.body)) out.body = a.body;
  if (Array.isArray(a.tags)) out.tags = a.tags.filter(str);
  if (oneOf<Priority>(PRIORITIES, a.priority)) out.priority = a.priority;
  if (a.type === 'set_team') out.teamId = str(a.team_id) ? a.team_id : null;
  if (a.type === 'assign') out.userId = str(a.user_id) ? a.user_id : null;
  if (num(a.hours)) out.hours = a.hours;
  if (a.until === 'next_opening') out.until = 'next_opening';
  if (a.type === 'apply_sla') out.policyId = str(a.policy_id) ? a.policy_id : null;
  if (a.type === 'start_flow') out.flowId = str(a.flow_id) ? a.flow_id : null;
  if (a.type === 'send_message') {
    const options = toOptions(a.options);
    if (options) out.options = options;
  }
  return out;
}

function toOptions(o: unknown): ActionOptions | null {
  if (!isRec(o) || !Array.isArray(o.items)) return null;
  const items = o.items.flatMap((i: unknown) =>
    isRec(i) && str(i.title) ? [{ title: i.title, description: str(i.description) ? i.description : '' }] : [],
  );
  if (items.length === 0) return null;
  return { items, ...(str(o.list_button) && o.list_button ? { listButton: o.list_button } : {}) };
}

function toRule(res: Res, r: unknown = res.data): Rule {
  if (
    !isRec(r) ||
    !str(r.id) ||
    !str(r.name) ||
    !oneOf<AutomationEvent>(EVENTS, r.event) ||
    !Array.isArray(r.actions) ||
    !num(r.position) ||
    !num(r.version) ||
    !str(r.updated_at)
  ) {
    throw bad(res);
  }
  return {
    id: r.id,
    name: r.name,
    description: str(r.description) ? r.description : '',
    event: r.event,
    waitMinutes: num(r.wait_minutes) ? r.wait_minutes : null,
    conditions: toConditions(res, r.conditions),
    actions: (r.actions as unknown[]).map((a) => toAction(res, a)),
    stopAfterMatch: r.stop_after_match === true,
    position: r.position,
    active: r.active === true,
    broken: r.broken === true,
    lastActedAt: str(r.last_acted_at) ? new Date(r.last_acted_at) : null,
    version: r.version,
    updatedAt: new Date(r.updated_at),
  };
}

/** Only the fields of the action's type go out, as the contract expects. */
export function toActionDto(a: Action): ActionDto {
  switch (a.type) {
    case 'send_message':
      return {
        type: a.type,
        body: a.body ?? '',
        ...(a.options
          ? {
              options: {
                items: a.options.items.map((i) => ({
                  title: i.title,
                  ...(i.description ? { description: i.description } : {}),
                })),
                ...(a.options.listButton ? { list_button: a.options.listButton } : {}),
              },
            }
          : {}),
      };
    case 'add_note':
      return { type: a.type, body: a.body ?? '' };
    case 'add_tags':
    case 'remove_tags':
      return { type: a.type, tags: a.tags ?? [] };
    case 'set_priority':
      return { type: a.type, priority: a.priority ?? 'none' };
    case 'set_team':
      return { type: a.type, team_id: a.teamId ?? null };
    case 'assign':
      return { type: a.type, user_id: a.userId ?? null };
    case 'snooze':
      return a.until ? { type: a.type, until: a.until } : { type: a.type, hours: a.hours ?? 1 };
    case 'apply_sla':
      return a.policyId ? { type: a.type, policy_id: a.policyId } : { type: a.type };
    case 'start_flow':
      return a.flowId ? { type: a.type, flow_id: a.flowId } : { type: a.type };
    default:
      return { type: a.type };
  }
}

function toConditionsDto(c: Conditions): ConditionsDto {
  const conds = (list: Condition[]) => list.map((x) => ({ field: x.field, op: x.op, values: x.values }));
  return {
    match: c.match,
    conditions: conds(c.conditions),
    ...(c.groups.length > 0
      ? { groups: c.groups.map((g) => ({ match: g.match, conditions: conds(g.conditions) })) }
      : {}),
  };
}

export function toFieldsDto(f: RuleFields): FieldsDto {
  return {
    name: f.name,
    description: f.description,
    event: f.event,
    wait_minutes: eventWaits(f.event) ? f.waitMinutes : null,
    conditions: toConditionsDto(f.conditions),
    actions: f.actions.map(toActionDto),
    stop_after_match: f.stopAfterMatch,
  };
}

function toRun(res: Res, r: unknown): Run {
  if (
    !isRec(r) ||
    !str(r.id) ||
    !oneOf<AutomationEvent>(EVENTS, r.event) ||
    !str(r.conversation_id) ||
    !num(r.conversation_number) ||
    !oneOf<Outcome>(OUTCOMES, r.outcome) ||
    !str(r.created_at)
  ) {
    throw bad(res);
  }
  const actions = Array.isArray(r.actions) ? (r.actions as unknown[]) : [];
  return {
    id: r.id,
    event: r.event,
    conversationId: r.conversation_id,
    conversationNumber: r.conversation_number,
    ruleVersion: num(r.rule_version) ? r.rule_version : 0,
    depth: num(r.depth) ? r.depth : 0,
    outcome: r.outcome,
    actions: actions.flatMap((a): ActionResult[] =>
      isRec(a) &&
      num(a.index) &&
      oneOf<ActionType>(ACTION_TYPES, a.type) &&
      (a.result === 'applied' || a.result === 'unchanged' || a.result === 'skipped' || a.result === 'queued')
        ? [{ index: a.index, type: a.type, result: a.result, reason: str(a.reason) ? a.reason : null }]
        : [],
    ),
    createdAt: new Date(r.created_at),
  };
}

function toAutoReplies(res: Res): AutoReplies {
  const a = res.data;
  if (!isRec(a) || !num(a.version) || !Array.isArray(a.hours)) throw bad(res);
  return {
    timeZone: str(a.time_zone) ? a.time_zone : '',
    hours: (a.hours as unknown[]).map((d): Day => {
      if (!isRec(d) || (d.mode !== 'closed' && d.mode !== 'all_day' && d.mode !== 'range')) throw bad(res);
      return { mode: d.mode, opens: str(d.opens) ? d.opens : '', closes: str(d.closes) ? d.closes : '' };
    }),
    greeting: str(a.greeting_message) ? a.greeting_message : '',
    outOfOffice: str(a.out_of_office_message) ? a.out_of_office_message : '',
    autoResolveHours: num(a.auto_resolve_hours) ? a.auto_resolve_hours : 0,
    autoResolveMessage: str(a.auto_resolve_message) ? a.auto_resolve_message : '',
    autoResolveWaiting: a.auto_resolve_waiting === true,
    version: a.version,
  };
}

export class HttpAutomationsApiAdapter implements AutomationsApiPort {
  async listRules(): Promise<Rule[]> {
    const res = await listAutomations();
    ensureStatus(res, 200);
    if (!isRec(res.data) || !Array.isArray(res.data.items)) throw bad(res);
    return (res.data.items as unknown[]).map((r) => toRule(res, r));
  }

  async createRule(fields: RuleFields): Promise<Rule> {
    const res = await createAutomation(toFieldsDto(fields));
    ensureStatus(res, 201);
    return toRule(res);
  }

  async updateRule(id: string, version: number, fields: RuleFields): Promise<Rule> {
    const res = await updateAutomation(id, { version, ...toFieldsDto(fields) });
    ensureStatus(res, 200);
    return toRule(res);
  }

  async setActive(id: string, active: boolean): Promise<Rule> {
    const res = await setAutomationActive(id, { active });
    ensureStatus(res, 200);
    return toRule(res);
  }

  async cloneRule(id: string, prefix: string): Promise<Rule> {
    const res = await cloneAutomation(id, { prefix });
    ensureStatus(res, 201);
    return toRule(res);
  }

  async deleteRule(id: string): Promise<void> {
    ensureStatus(await deleteAutomation(id), 204);
  }

  async reorder(ids: string[]): Promise<void> {
    ensureStatus(await reorderAutomations({ ids }), 204);
  }

  async testRule(fields: RuleFields): Promise<TestResult> {
    const res = await testAutomation(toFieldsDto(fields));
    ensureStatus(res, 200);
    const d = res.data;
    if (!isRec(d) || !num(d.sample) || !num(d.matched) || !Array.isArray(d.items)) throw bad(res);
    return {
      sample: d.sample,
      matched: d.matched,
      items: (d.items as unknown[]).map((m) => {
        if (!isRec(m) || !str(m.conversation_id) || !num(m.number)) throw bad(res);
        return {
          conversationId: m.conversation_id,
          number: m.number,
          contactName: str(m.contact_name) ? m.contact_name : '',
        };
      }),
    };
  }

  async listRuns(id: string, cursor: string | null): Promise<RunsPage> {
    const res = await listAutomationRuns(id, { limit: 50, ...(cursor ? { cursor } : {}) });
    ensureStatus(res, 200);
    if (!isRec(res.data) || !Array.isArray(res.data.items)) throw bad(res);
    return {
      items: (res.data.items as unknown[]).map((r) => toRun(res, r)),
      next: str(res.data.next_cursor) ? res.data.next_cursor : null,
    };
  }

  async stageChoices(): Promise<StageChoice[]> {
    const res = await call('/api/v1/pipelines');
    ensureStatus(res, 200);
    const pipelines = isRec(res.data) && Array.isArray(res.data.items) ? res.data.items.filter(isRec) : [];
    return pipelines.flatMap((p) =>
      (Array.isArray(p.stages) ? p.stages.filter(isRec) : []).map((s) => ({
        id: str(s.id) ? s.id : '',
        pipeline: str(p.name) ? p.name : '',
        stage: str(s.name) ? s.name : '',
      })),
    );
  }

  async getAutoReplies(inboxId: string): Promise<AutoReplies> {
    const res = await getInboxAutoReplies(inboxId);
    ensureStatus(res, 200);
    return toAutoReplies(res);
  }

  async saveAutoReplies(inboxId: string, v: AutoReplies): Promise<AutoReplies> {
    const res = await saveInboxAutoReplies(inboxId, {
      time_zone: v.timeZone.trim(),
      hours: v.hours.map((d) =>
        d.mode === 'range' ? { mode: d.mode, opens: d.opens, closes: d.closes } : { mode: d.mode },
      ),
      greeting_message: v.greeting.trim(),
      out_of_office_message: v.outOfOffice.trim(),
      auto_resolve_hours: v.autoResolveHours,
      auto_resolve_message: v.autoResolveHours > 0 ? v.autoResolveMessage.trim() : '',
      auto_resolve_waiting: v.autoResolveHours > 0 && v.autoResolveWaiting,
      version: v.version,
    });
    ensureStatus(res, 200);
    return toAutoReplies(res);
  }
}
