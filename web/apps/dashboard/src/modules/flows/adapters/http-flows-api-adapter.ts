import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import {
  FlowArchivedError,
  FlowConflictError,
  FlowForbiddenError,
  FlowHasRunsError,
  FlowNotFoundError,
  FlowNotPublishableError,
  FlowValidationError,
} from '../domain/errors';
import {
  FLOW_ACTIONS,
  type Flow,
  type FlowAction,
  type FlowChanges,
  type FlowEdge,
  type FlowNode,
  type FlowOption,
  type FlowStatus,
  type FlowSummary,
  type Graph,
  NODE_TYPES,
  type NodeData,
  PRIORITIES,
  type Problem,
  SAVE_TO,
  type TestEffect,
  type TestEffectKind,
  type TestInput,
  type TestMessage,
  type TestResult,
  type TestRun,
  type TestState,
  VALIDATIONS,
} from '../domain/flow';
import type { FlowsApiPort } from '../ports/flows-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The builder is a lazy page: customFetch with the contract's paths keeps this adapter in its
// chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null && !Array.isArray(d);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const oneOf = <T extends string>(all: readonly T[], v: unknown, fallback: T): T => all.find((x) => x === v) ?? fallback;
const idOrNull = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);

/** "nodes.ask-1.timeout" → the block and its exit, as the builder marks them. */
export function problemOfField(field: string, code: string): Problem {
  const m = /^nodes\.([A-Za-z0-9_-]+)(?:\.(.+))?$/.exec(field);
  if (!m) return { code };
  return { nodeId: m[1], ...(m[2] ? { handle: m[2] } : {}), code };
}

export function toError(res: Res): Error {
  const d = isRec(res.data) ? res.data : {};
  const code = str(d.code);
  const errs = list(d.errors).filter(isRec);
  if (code === 'flow_not_publishable') {
    return new FlowNotPublishableError(errs.map((e) => problemOfField(str(e.field), str(e.code))));
  }
  if (code === 'validation_failed') {
    return new FlowValidationError(errs.map((e) => ({ field: str(e.field), code: str(e.code) })));
  }
  if (code === 'version_conflict') return new FlowConflictError();
  if (code === 'flow_archived') return new FlowArchivedError();
  if (code === 'flow_has_runs') return new FlowHasRunsError();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new FlowForbiddenError();
  if (res.status === 404) return new FlowNotFoundError();
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>, status = 200): Promise<Res> {
  const res = await p;
  if (res.status !== status) throw toError(res);
  return res;
}

const STATUSES: readonly FlowStatus[] = ['draft', 'published', 'archived'];

function toOption(v: unknown): FlowOption {
  const r = isRec(v) ? v : {};
  const description = str(r.description);
  return { id: str(r.id), title: str(r.title), ...(description ? { description } : {}) };
}

function toAction(v: unknown): FlowAction {
  const r = isRec(v) ? v : {};
  const type = oneOf(FLOW_ACTIONS, r.type, 'add_tags');
  switch (type) {
    case 'add_tags':
    case 'remove_tags':
      return { type, tags: list(r.tags).map(str).filter(Boolean) };
    case 'set_priority':
      return { type, priority: oneOf(PRIORITIES, r.priority, 'none') };
    case 'set_team':
      return { type, teamId: idOrNull(r.team_id) };
    case 'assign':
      return { type, userId: idOrNull(r.user_id) };
  }
}

function toData(v: unknown): NodeData {
  const r = isRec(v) ? v : {};
  const d: NodeData = {};
  if (typeof r.text === 'string') d.text = r.text;
  if (Array.isArray(r.options)) d.options = r.options.map(toOption);
  if (typeof r.list_button === 'string') d.listButton = r.list_button;
  if (typeof r.timeout_minutes === 'number') d.timeoutMinutes = r.timeout_minutes;
  if (typeof r.key === 'string') d.key = r.key;
  if (typeof r.validate === 'string') d.validate = oneOf(VALIDATIONS, r.validate, 'text');
  if (typeof r.save_to === 'string') d.saveTo = oneOf(SAVE_TO, r.save_to, '');
  if (typeof r.attribute === 'string') d.attribute = r.attribute;
  if (typeof r.retry === 'string') d.retry = r.retry;
  if (isRec(r.conditions)) d.conditions = r.conditions;
  if (Array.isArray(r.actions)) d.actions = r.actions.map(toAction);
  if (typeof r.minutes === 'number') d.minutes = r.minutes;
  if ('team_id' in r) d.teamId = idOrNull(r.team_id);
  if (typeof r.resolve === 'boolean') d.resolve = r.resolve;
  return d;
}

function toNode(v: unknown): FlowNode {
  const r = isRec(v) ? v : {};
  const p = isRec(r.position) ? r.position : {};
  return {
    id: str(r.id),
    type: oneOf(NODE_TYPES, r.type, 'message'),
    position: { x: num(p.x), y: num(p.y) },
    data: toData(r.data),
  };
}

function toEdge(v: unknown): FlowEdge {
  const r = isRec(v) ? v : {};
  return { id: str(r.id), source: str(r.source), sourceHandle: str(r.source_handle), target: str(r.target) };
}

export function toGraph(v: unknown): Graph {
  const r = isRec(v) ? v : {};
  return { nodes: list(r.nodes).map(toNode), edges: list(r.edges).map(toEdge) };
}

function toProblem(v: unknown): Problem {
  const r = isRec(v) ? v : {};
  const nodeId = str(r.node_id);
  const handle = str(r.handle);
  return { code: str(r.code), ...(nodeId ? { nodeId } : {}), ...(handle ? { handle } : {}) };
}

export function toFlow(v: unknown): Flow {
  const r = isRec(v) ? v : {};
  return {
    id: str(r.id),
    name: str(r.name),
    description: str(r.description),
    status: oneOf(STATUSES, r.status, 'draft'),
    publishedVersion: num(r.published_version),
    version: num(r.version),
    graph: toGraph(r.graph),
    problems: list(r.problems).map(toProblem),
    warnings: list(r.warnings).map(toProblem),
    createdAt: new Date(str(r.created_at)),
    updatedAt: new Date(str(r.updated_at)),
  };
}

export function toSummary(v: unknown): FlowSummary {
  const r = isRec(v) ? v : {};
  return {
    id: str(r.id),
    name: str(r.name),
    description: str(r.description),
    status: oneOf(STATUSES, r.status, 'draft'),
    publishedVersion: num(r.published_version),
    activeRuns: num(r.active_runs),
    version: num(r.version),
    updatedAt: new Date(str(r.updated_at)),
  };
}

function actionDto(a: FlowAction): Rec {
  switch (a.type) {
    case 'add_tags':
    case 'remove_tags':
      return { type: a.type, tags: a.tags ?? [] };
    case 'set_priority':
      return { type: a.type, priority: a.priority ?? 'none' };
    case 'set_team':
      return { type: a.type, team_id: a.teamId ?? null };
    case 'assign':
      return { type: a.type, user_id: a.userId ?? null };
  }
}

function dataDto(d: NodeData): Rec {
  const out: Rec = {};
  if (d.text !== undefined) out.text = d.text;
  if (d.options !== undefined)
    out.options = d.options.map((o) => ({
      id: o.id,
      title: o.title,
      ...(o.description ? { description: o.description } : {}),
    }));
  if (d.listButton !== undefined) out.list_button = d.listButton;
  if (d.timeoutMinutes !== undefined) out.timeout_minutes = d.timeoutMinutes;
  if (d.key !== undefined) out.key = d.key;
  if (d.validate !== undefined) out.validate = d.validate;
  if (d.saveTo !== undefined) out.save_to = d.saveTo;
  if (d.attribute !== undefined) out.attribute = d.attribute;
  if (d.retry !== undefined) out.retry = d.retry;
  if (d.conditions !== undefined) out.conditions = d.conditions;
  if (d.actions !== undefined) out.actions = d.actions.map(actionDto);
  if (d.minutes !== undefined) out.minutes = d.minutes;
  if (d.teamId !== undefined) out.team_id = d.teamId;
  if (d.resolve !== undefined) out.resolve = d.resolve;
  return out;
}

export function graphDto(g: Graph): Rec {
  return {
    nodes: g.nodes.map((n) => ({
      id: n.id,
      type: n.type,
      position: { x: Math.round(n.position.x), y: Math.round(n.position.y) },
      data: dataDto(n.data),
    })),
    edges: g.edges.map((e) => ({ id: e.id, source: e.source, source_handle: e.sourceHandle, target: e.target })),
  };
}

const TEST_STATES: readonly TestState[] = ['active', 'completed', 'handed_off', 'stopped', 'failed'];
const EFFECTS: readonly TestEffectKind[] = ['actions', 'saved', 'handoff', 'assistant', 'end'];

function toRun(v: unknown): TestRun {
  const r = isRec(v) ? v : {};
  const answers: Record<string, string> = {};
  if (isRec(r.answers)) for (const [k, a] of Object.entries(r.answers)) answers[k] = str(a);
  return {
    nodeId: str(r.node_id),
    waiting: r.waiting === true,
    waitUntil: typeof r.wait_until === 'string' ? r.wait_until : null,
    retries: num(r.retries),
    steps: num(r.steps),
    answers,
    state: oneOf(TEST_STATES, r.state, 'active'),
    reason: str(r.reason),
  };
}

function runDto(r: TestRun): Rec {
  return {
    ...(r.nodeId ? { node_id: r.nodeId } : {}),
    waiting: r.waiting === true,
    ...(r.waitUntil ? { wait_until: r.waitUntil } : {}),
    retries: r.retries ?? 0,
    steps: r.steps ?? 0,
    answers: r.answers ?? {},
    ...(r.state ? { state: r.state } : {}),
    ...(r.reason ? { reason: r.reason } : {}),
  };
}

function toMessage(v: unknown): TestMessage {
  const r = isRec(v) ? v : {};
  return { text: str(r.text), options: list(r.options).map(toOption), listButton: str(r.list_button) };
}

function toEffect(v: unknown): TestEffect {
  const r = isRec(v) ? v : {};
  return {
    kind: oneOf(EFFECTS, r.kind, 'end'),
    detail: str(r.detail),
    teamId: idOrNull(r.team_id),
    actions: list(r.actions).map(toAction),
  };
}

function inputDto(i: TestInput): { input: Rec; condition?: boolean } {
  switch (i.kind) {
    case 'answer':
      return { input: { kind: 'answer', ...(i.option ? { option: i.option } : { text: i.text ?? '' }) } };
    case 'resume':
      return { input: { kind: 'resume' }, condition: i.condition };
    default:
      return { input: { kind: i.kind } };
  }
}

export class HttpFlowsApiAdapter implements FlowsApiPort {
  async list(archived: boolean): Promise<FlowSummary[]> {
    const res = await ok(call(`/api/v1/flows${archived ? '?archived=true' : ''}`, 'GET'));
    return list(isRec(res.data) ? res.data.items : []).map(toSummary);
  }

  async get(id: string): Promise<Flow> {
    return toFlow((await ok(call(`/api/v1/flows/${id}`, 'GET'))).data);
  }

  async create(name: string, graph: Graph): Promise<Flow> {
    return toFlow((await ok(call('/api/v1/flows', 'POST', { name, graph: graphDto(graph) }), 201)).data);
  }

  async update(id: string, version: number, changes: FlowChanges): Promise<Flow> {
    const body: Rec = { version };
    if (changes.name !== undefined) body.name = changes.name;
    if (changes.description !== undefined) body.description = changes.description;
    if (changes.graph !== undefined) body.graph = graphDto(changes.graph);
    return toFlow((await ok(call(`/api/v1/flows/${id}`, 'PATCH', body))).data);
  }

  async publish(id: string, version: number): Promise<{ flow: Flow; number: number }> {
    const res = await ok(call(`/api/v1/flows/${id}/publish`, 'POST', { version }));
    const d = isRec(res.data) ? res.data : {};
    return { flow: toFlow(d.flow), number: num(d.number) };
  }

  async archive(id: string): Promise<Flow> {
    return toFlow((await ok(call(`/api/v1/flows/${id}/archive`, 'POST'))).data);
  }

  async restore(id: string): Promise<Flow> {
    return toFlow((await ok(call(`/api/v1/flows/${id}/restore`, 'POST'))).data);
  }

  async remove(id: string): Promise<void> {
    await ok(call(`/api/v1/flows/${id}`, 'DELETE'), 204);
  }

  async test(graph: Graph, run: TestRun | null, input: TestInput): Promise<TestResult> {
    const res = await ok(
      call('/api/v1/flows/test', 'POST', {
        graph: graphDto(graph),
        ...(run ? { run: runDto(run) } : {}),
        ...inputDto(input),
      }),
    );
    const d = isRec(res.data) ? res.data : {};
    return {
      run: toRun(d.run),
      visited: list(d.visited).map(str),
      messages: list(d.messages).map(toMessage),
      effects: list(d.effects).map(toEffect),
      askCondition: d.ask_condition === true,
    };
  }
}
