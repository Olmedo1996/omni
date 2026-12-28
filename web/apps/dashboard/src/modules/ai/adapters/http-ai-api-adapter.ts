import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type Assistant,
  type AssistantActions,
  type AssistantTestAction,
  type AssistantTestResult,
  type AssistantTestTurn,
  type CopilotTurn,
  type ExternalAction,
  type ExternalFields,
  type ExternalTestResult,
  type ExternalWithSecret,
  FAILURE_REASONS,
  type FailureReason,
  type FaqProposal,
  FEATURES,
  type Feature,
  type FieldProblem,
  type Model,
  type ModelFields,
  PROMPT_KEYS,
  PROVIDER_KINDS,
  type Prompt,
  type PromptKey,
  type Provider,
  type ProviderFields,
  type ProviderKind,
  type Reading,
  type ReadingKind,
  type ReadingStatus,
  type ReplySource,
  type RewriteStyle,
  type Settings,
  type SuggestedReply,
  type TestResult,
  USAGE_GROUPS,
  type UsageGroup,
  type UsageGroupBy,
  type UsageReport,
  type UsageSummary,
} from '../domain/ai';
import {
  ActionNameTakenError,
  BudgetReachedError,
  DailyLimitError,
  DisabledError,
  ForbiddenError,
  ModelTakenError,
  NameTakenError,
  NotConfiguredError,
  NotFoundError,
  ProviderFailedError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import type { AiApiPort } from '../ports/ai-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The AI screens and the composer's menu are lazy: the adapter calls customFetch with the
// contract's paths instead of the generated functions, so it stays in their chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown, signal?: AbortSignal) =>
  customFetch<Res>(path, {
    method,
    signal,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const numOrNull = (v: unknown): number | null => (typeof v === 'number' ? v : null);
const dateOrNull = (v: unknown): Date | null => (typeof v === 'string' && v !== '' ? new Date(v) : null);
const oneOf = <T extends string>(list: readonly T[], v: unknown, fallback: T): T =>
  (list as readonly unknown[]).includes(v) ? (v as T) : fallback;
const reason = (v: unknown): FailureReason | null =>
  (FAILURE_REASONS as readonly unknown[]).includes(v) ? (v as FailureReason) : null;
const items = (d: unknown): unknown[] => (isRec(d) && Array.isArray(d.items) ? d.items : []);

const CODES: Record<string, () => Error> = {
  ai_provider_name_taken: () => new NameTakenError(),
  ai_name_taken: () => new ActionNameTakenError(),
  ai_model_taken: () => new ModelTakenError(),
  version_conflict: () => new VersionConflictError(),
  ai_not_configured: () => new NotConfiguredError(),
  ai_disabled: () => new DisabledError(),
  ai_budget_reached: () => new BudgetReachedError(),
  ai_daily_limit: () => new DailyLimitError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
};

function fieldList(res: Res): FieldProblem[] {
  const errs = isRec(res.data) && Array.isArray(res.data.errors) ? res.data.errors : [];
  return errs.filter(isRec).map((e) => ({ field: str(e.field), code: str(e.code) }));
}

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && typeof res.data.code === 'string' ? res.data.code : undefined;
  if (code === 'validation_failed') return new ValidationError(fieldList(res));
  if (code === 'ai_provider_error') {
    const meta = isRec(res.data) && isRec(res.data.meta) ? res.data.meta : {};
    return new ProviderFailedError(reason(meta.reason) ?? 'unavailable');
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new ForbiddenError();
  if (res.status === 404) return new NotFoundError();
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>, ...accept: number[]): Promise<Res> {
  const res = await p;
  if (!(accept.length ? accept : [200]).includes(res.status)) throw toError(res);
  return res;
}

export function toProvider(d: unknown): Provider {
  const r = isRec(d) ? d : {};
  return {
    id: str(r.id),
    kind: oneOf<ProviderKind>(PROVIDER_KINDS, r.kind, 'openai_compatible'),
    name: str(r.name),
    baseUrl: str(r.base_url),
    hasKey: r.has_key === true,
    keyLast4: str(r.key_last4),
    lastError: reason(r.last_error),
    lastErrorAt: dateOrNull(r.last_error_at),
    lastOkAt: dateOrNull(r.last_ok_at),
    version: num(r.version),
  };
}

export function toModel(d: unknown): Model {
  const r = isRec(d) ? d : {};
  const features = Array.isArray(r.features) ? r.features : [];
  return {
    id: str(r.id),
    providerId: str(r.provider_id),
    model: str(r.model),
    purpose: r.purpose === 'embedding' ? 'embedding' : r.purpose === 'audio' ? 'audio' : 'chat',
    inputPrice: num(r.input_price_per_mtok),
    outputPrice: num(r.output_price_per_mtok),
    minutePrice: num(r.price_per_minute),
    vision: r.vision === true,
    features: features.filter((f): f is Feature => (FEATURES as readonly unknown[]).includes(f)),
    version: num(r.version),
  };
}

export function toSettings(d: unknown): Settings {
  const r = isRec(d) ? d : {};
  const m = isRec(r.models) ? r.models : {};
  const models: Partial<Record<Feature, string>> = {};
  for (const f of FEATURES) if (typeof m[f] === 'string' && m[f] !== '') models[f] = m[f] as string;
  return {
    enabled: r.enabled !== false,
    models,
    monthlyBudgetUsd: numOrNull(r.monthly_budget_usd),
    dailyCallsPerUser: num(r.daily_calls_per_user),
    autoTranscribe: r.auto_transcribe === true,
    autoReadImages: r.auto_read_images === true,
    autoTone: r.auto_tone === true,
    toneRaisesPriority: r.tone_raises_priority === true,
    version: num(r.version),
  };
}

const READING_STATUSES: readonly ReadingStatus[] = ['pending', 'running', 'done', 'failed', 'skipped'];

export function toReading(d: unknown): Reading {
  const r = isRec(d) ? d : {};
  const status = READING_STATUSES.find((s) => s === r.status) ?? 'failed';
  return {
    attachmentId: str(r.attachment_id),
    kind: r.kind === 'image' ? 'image' : 'transcript',
    status,
    reason: typeof r.reason === 'string' && r.reason !== '' ? r.reason : null,
    text: str(r.text),
    language: str(r.language),
    seconds: num(r.seconds),
  };
}

function toTest(d: unknown): TestResult {
  const r = isRec(d) ? d : {};
  return {
    ok: r.ok === true,
    reason: reason(r.reason),
    models: Array.isArray(r.models) ? r.models.filter((m): m is string => typeof m === 'string') : [],
  };
}

function toGroup(d: unknown): UsageGroup {
  const r = isRec(d) ? d : {};
  return {
    key: str(r.key),
    calls: num(r.calls),
    failed: num(r.failed),
    inputTokens: num(r.input_tokens),
    outputTokens: num(r.output_tokens),
    costUsd: num(r.cost_usd),
    estimated: num(r.estimated),
    audioSeconds: num(r.audio_seconds),
  };
}

export function toSummary(d: unknown): UsageSummary {
  const r = isRec(d) ? d : {};
  const f = isRec(r.features) ? r.features : {};
  return {
    enabled: r.enabled === true,
    month: str(r.month),
    spentUsd: num(r.spent_usd),
    monthlyBudgetUsd: numOrNull(r.monthly_budget_usd),
    budgetReached: r.budget_reached === true,
    features: Object.fromEntries(FEATURES.map((k) => [k, f[k] === true])) as Record<Feature, boolean>,
    dailyCap: num(r.daily_cap),
    usedToday: num(r.used_today),
  };
}

const text = (d: unknown) => (isRec(d) ? str(d.text) : '');

function toSources(d: unknown): ReplySource[] {
  const sources = isRec(d) && Array.isArray(d.sources) ? d.sources.filter(isRec) : [];
  return sources.map((r) => ({
    sourceId: str(r.source_id),
    kind: r.kind === 'faq' || r.kind === 'page' || r.kind === 'pdf' ? r.kind : 'article',
    title: str(r.title),
    url: typeof r.url === 'string' && r.url !== '' ? r.url : null,
  }));
}

export function toTurn(d: unknown): CopilotTurn {
  const r = isRec(d) ? d : {};
  return {
    id: str(r.id),
    role: r.role === 'assistant' ? 'assistant' : 'user',
    content: str(r.content),
    sources: toSources(r),
    createdAt: new Date(str(r.created_at)),
  };
}

const strs = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []);
const on = (v: unknown): boolean => isRec(v) && v.enabled === true;

/** The assistant's actions (spec 0064); missing parts are off, the handoff note on. */
export function toActions(d: unknown): AssistantActions {
  const r = isRec(d) ? d : {};
  const sub = (k: string): Rec => (isRec(r[k]) ? (r[k] as Rec) : {});
  return {
    labels: { enabled: on(r.labels), allowed: strs(sub('labels').allowed) },
    priority: { enabled: on(r.priority) },
    contactFields: { enabled: on(r.contact_fields) },
    conversationAttributes: {
      enabled: on(r.conversation_attributes),
      allowed: strs(sub('conversation_attributes').allowed),
    },
    teams: {
      enabled: on(r.teams),
      allowed: (Array.isArray(sub('teams').allowed) ? (sub('teams').allowed as unknown[]) : []).flatMap((t) =>
        isRec(t) && typeof t.team_id === 'string' ? [{ teamId: t.team_id, when: str(t.when) }] : [],
      ),
    },
    resolve: { enabled: on(r.resolve), message: str(sub('resolve').message) },
    handoffNote: { enabled: isRec(r.handoff_note) ? r.handoff_note.enabled !== false : true },
  };
}

const actionsBody = (a: AssistantActions) => ({
  labels: { enabled: a.labels.enabled, allowed: a.labels.allowed },
  priority: { enabled: a.priority.enabled },
  contact_fields: { enabled: a.contactFields.enabled },
  conversation_attributes: { enabled: a.conversationAttributes.enabled, allowed: a.conversationAttributes.allowed },
  teams: {
    enabled: a.teams.enabled,
    allowed: a.teams.allowed.map((t) => ({ team_id: t.teamId, when: t.when.trim() })),
  },
  resolve: { enabled: a.resolve.enabled, message: a.resolve.message.trim() },
  handoff_note: { enabled: a.handoffNote.enabled },
});

const TEST_KINDS: AssistantTestAction['kind'][] = [
  'label',
  'priority',
  'contact',
  'attribute',
  'team',
  'resolve',
  'note',
  'external',
];

function toTestActions(v: unknown): AssistantTestAction[] {
  return (Array.isArray(v) ? v : []).flatMap((a) => {
    const kind = isRec(a) ? TEST_KINDS.find((k) => k === a.kind) : undefined;
    if (!isRec(a) || !kind) return [];
    const outcome = oneOf<AssistantTestAction['outcome']>(
      ['simulated', 'refused', 'done', 'failed'],
      a.outcome,
      'simulated',
    );
    return [{ kind, name: str(a.name), outcome, result: str(a.result) }];
  });
}

const METHODS = ['GET', 'POST'] as const;
const AUTH_KINDS = ['none', 'bearer', 'header', 'basic'] as const;
const IDENTITIES = ['none', 'phone', 'identifier'] as const;
const PARAM_TYPES = ['text', 'number', 'boolean'] as const;

export function toExternal(d: unknown): ExternalAction {
  const r = isRec(d) ? d : {};
  const auth = isRec(r.auth) ? r.auth : {};
  return {
    id: str(r.id),
    name: str(r.name),
    description: str(r.description),
    method: oneOf(METHODS, r.method, 'GET'),
    url: str(r.url),
    authKind: oneOf(AUTH_KINDS, auth.kind, 'none'),
    authHeader: str(auth.header),
    hasCredential: auth.has_credential === true,
    headers: (Array.isArray(r.headers) ? r.headers : [])
      .filter(isRec)
      .map((h) => ({ name: str(h.name), value: str(h.value) })),
    params: (Array.isArray(r.params) ? r.params : []).filter(isRec).map((p) => ({
      name: str(p.name),
      type: oneOf(PARAM_TYPES, p.type, 'text'),
      description: str(p.description),
      required: p.required === true,
    })),
    identity: oneOf(IDENTITIES, r.identity, 'none'),
    body: str(r.body),
    fields: (Array.isArray(r.fields) ? r.fields : []).filter((f): f is string => typeof f === 'string'),
    enabled: r.enabled === true,
    version: num(r.version),
    lastCalledAt: dateOrNull(r.last_called_at),
    lastStatus: str(r.last_status),
  };
}

function externalBody(f: ExternalFields) {
  return {
    name: f.name.trim(),
    description: f.description.trim(),
    method: f.method,
    url: f.url.trim(),
    auth: {
      kind: f.authKind,
      ...(f.authKind === 'header' ? { header: f.authHeader.trim() } : {}),
      ...(f.authKind !== 'none' && f.credential ? { credential: f.credential } : {}),
    },
    headers: f.headers.filter((h) => h.name.trim() !== ''),
    params: f.params.map((p) => ({
      name: p.name.trim(),
      type: p.type,
      required: p.required,
      ...(p.description.trim() ? { description: p.description.trim() } : {}),
    })),
    identity: f.identity,
    body: f.method === 'POST' ? f.body : '',
    fields: f.fields,
    enabled: f.enabled,
  };
}

function toWithSecret(d: unknown): ExternalWithSecret {
  const r = isRec(d) ? d : {};
  return { action: toExternal(r.action), secret: str(r.signing_secret) };
}

export function toAssistant(d: unknown): Assistant {
  const r = isRec(d) ? d : {};
  return {
    enabled: r.enabled === true,
    name: str(r.name),
    guidelines: str(r.guidelines),
    guardrails: str(r.guardrails),
    handoffMessage: str(r.handoff_message),
    modelId: typeof r.model_id === 'string' && r.model_id !== '' ? r.model_id : null,
    maxReplies: num(r.max_replies) || 5,
    memorySource: r.memory_source === 'assistant' || r.memory_source === 'all' ? r.memory_source : 'none',
    memoryAvoid: str(r.memory_avoid),
    contactAttributes: Array.isArray(r.contact_attributes)
      ? r.contact_attributes.filter((k) => typeof k === 'string')
      : [],
    actions: toActions(r.actions),
    configured: r.configured === true,
    version: num(r.version),
  };
}

const assistantBody = (a: Assistant) => ({
  enabled: a.enabled,
  name: a.name.trim(),
  guidelines: a.guidelines.trim(),
  guardrails: a.guardrails.trim(),
  handoff_message: a.handoffMessage.trim(),
  model_id: a.modelId,
  max_replies: a.maxReplies,
  memory_source: a.memorySource,
  memory_avoid: a.memoryAvoid.trim(),
  contact_attributes: a.contactAttributes,
  actions: actionsBody(a.actions),
  version: a.version,
});

export function toAssistantTest(d: unknown): AssistantTestResult {
  const r = isRec(d) ? d : {};
  const sources = toSources(r);
  const costUsd = num(r.cost_usd);
  const actions = toTestActions(r.actions);
  if (r.action === 'reply') return { action: 'reply', text: str(r.text), sources, costUsd, actions };
  const reason = r.reason === 'asked_human' || r.reason === 'team' ? r.reason : 'no_answer';
  return { action: 'handoff', reason, sources, costUsd, actions };
}

/** The AI API over HTTP (spec 0040 §7). */
export class HttpAiApiAdapter implements AiApiPort {
  async listProviders() {
    return items((await ok(call('/api/v1/ai/providers', 'GET'))).data).map(toProvider);
  }

  async createProvider(f: ProviderFields) {
    const body: Rec = { kind: f.kind, name: f.name, base_url: f.baseUrl };
    if (f.apiKey) body.api_key = f.apiKey;
    return toProvider((await ok(call('/api/v1/ai/providers', 'POST', body), 201)).data);
  }

  async updateProvider(id: string, version: number, f: Partial<ProviderFields>) {
    const body: Rec = { version };
    if (f.name !== undefined) body.name = f.name;
    if (f.baseUrl !== undefined) body.base_url = f.baseUrl;
    if (f.apiKey !== undefined) body.api_key = f.apiKey;
    return toProvider((await ok(call(`/api/v1/ai/providers/${id}`, 'PATCH', body))).data);
  }

  async deleteProvider(id: string) {
    await ok(call(`/api/v1/ai/providers/${id}`, 'DELETE'), 204);
  }

  async testProvider(id: string) {
    return toTest((await ok(call(`/api/v1/ai/providers/${id}/test`, 'POST'))).data);
  }

  async listModels() {
    return items((await ok(call('/api/v1/ai/models', 'GET'))).data).map(toModel);
  }

  async createModel(f: ModelFields) {
    const body = {
      provider_id: f.providerId,
      model: f.model,
      purpose: f.purpose,
      input_price_per_mtok: f.inputPrice,
      output_price_per_mtok: f.outputPrice,
      price_per_minute: f.minutePrice,
      vision: f.vision,
    };
    return toModel((await ok(call('/api/v1/ai/models', 'POST', body), 201)).data);
  }

  async updateModel(id: string, version: number, f: Partial<Omit<ModelFields, 'providerId' | 'purpose'>>) {
    const body: Rec = { version };
    if (f.model !== undefined) body.model = f.model;
    if (f.inputPrice !== undefined) body.input_price_per_mtok = f.inputPrice;
    if (f.outputPrice !== undefined) body.output_price_per_mtok = f.outputPrice;
    if (f.minutePrice !== undefined) body.price_per_minute = f.minutePrice;
    if (f.vision !== undefined) body.vision = f.vision;
    return toModel((await ok(call(`/api/v1/ai/models/${id}`, 'PATCH', body))).data);
  }

  async deleteModel(id: string) {
    await ok(call(`/api/v1/ai/models/${id}`, 'DELETE'), 204);
  }

  async testModel(id: string) {
    return toTest((await ok(call(`/api/v1/ai/models/${id}/test`, 'POST'))).data);
  }

  async getSettings() {
    return toSettings((await ok(call('/api/v1/ai/settings', 'GET'))).data);
  }

  async saveSettings(s: Settings) {
    const models = Object.fromEntries(FEATURES.map((f) => [f, s.models[f] ?? null]));
    const body = {
      enabled: s.enabled,
      models,
      monthly_budget_usd: s.monthlyBudgetUsd,
      daily_calls_per_user: s.dailyCallsPerUser,
      auto_transcribe: s.autoTranscribe,
      auto_read_images: s.autoReadImages,
      auto_tone: s.autoTone,
      tone_raises_priority: s.toneRaisesPriority,
      version: s.version,
    };
    return toSettings((await ok(call('/api/v1/ai/settings', 'PUT', body))).data);
  }

  async listPrompts(): Promise<Prompt[]> {
    return items((await ok(call('/api/v1/ai/prompts', 'GET'))).data)
      .filter(isRec)
      .map((r) => ({
        key: oneOf<PromptKey>(PROMPT_KEYS, r.key, 'improve'),
        content: str(r.content),
        defaultContent: str(r.default_content),
        custom: r.custom === true,
      }));
  }

  async savePrompt(key: PromptKey, content: string) {
    await ok(call(`/api/v1/ai/prompts/${key}`, 'PUT', { content }), 204);
  }

  async resetPrompt(key: PromptKey) {
    await ok(call(`/api/v1/ai/prompts/${key}`, 'DELETE'), 204);
  }

  async usage(month: string | null, group: UsageGroupBy): Promise<UsageReport> {
    const q = new URLSearchParams({ group });
    if (month) q.set('month', month);
    const d = (await ok(call(`/api/v1/ai/usage?${q}`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    return {
      month: str(r.month),
      group: oneOf<UsageGroupBy>(USAGE_GROUPS, r.group, group),
      items: items(d).map(toGroup),
      total: toGroup(r.total),
    };
  }

  async summary() {
    return toSummary((await ok(call('/api/v1/ai/usage/summary', 'GET'))).data);
  }

  async rewrite(conversationId: string, t: string, style: RewriteStyle, requestId: string, signal?: AbortSignal) {
    const body = { text: t, style, request_id: requestId };
    return text((await ok(call(`/api/v1/conversations/${conversationId}/ai/rewrite`, 'POST', body, signal))).data);
  }

  async suggestReply(conversationId: string, requestId: string, signal?: AbortSignal): Promise<SuggestedReply> {
    const body = { request_id: requestId };
    const d = (await ok(call(`/api/v1/conversations/${conversationId}/ai/reply`, 'POST', body, signal))).data;
    return { text: text(d), sources: toSources(d) };
  }

  async summarize(conversationId: string, requestId: string, signal?: AbortSignal) {
    const body = { request_id: requestId };
    return text((await ok(call(`/api/v1/conversations/${conversationId}/ai/summary`, 'POST', body, signal))).data);
  }

  async readings(conversationId: string) {
    return items((await ok(call(`/api/v1/conversations/${conversationId}/ai/readings`, 'GET'))).data).map(toReading);
  }

  async requestReading(attachmentId: string, kind: ReadingKind) {
    return toReading((await ok(call(`/api/v1/attachments/${attachmentId}/reading`, 'POST', { kind }), 202)).data);
  }

  async copilotHistory(conversationId: string) {
    return items((await ok(call(`/api/v1/conversations/${conversationId}/copilot`, 'GET'))).data).map(toTurn);
  }

  async askCopilot(conversationId: string, message: string, requestId: string, signal?: AbortSignal) {
    const body = { message, request_id: requestId };
    const d = (await ok(call(`/api/v1/conversations/${conversationId}/copilot`, 'POST', body, signal))).data;
    return { text: text(d), sources: toSources(d) };
  }

  async clearCopilot(conversationId: string) {
    await ok(call(`/api/v1/conversations/${conversationId}/copilot`, 'DELETE'), 204);
  }

  async proposeFaq(conversationId: string, requestId: string, signal?: AbortSignal): Promise<FaqProposal> {
    const body = { request_id: requestId };
    const d = (await ok(call(`/api/v1/conversations/${conversationId}/ai/faq`, 'POST', body, signal))).data;
    const r = isRec(d) ? d : {};
    return { question: str(r.question), answer: str(r.answer) };
  }

  async listExternal() {
    return items((await ok(call('/api/v1/ai/actions', 'GET'))).data).map(toExternal);
  }

  async createExternal(f: ExternalFields) {
    return toWithSecret((await ok(call('/api/v1/ai/actions', 'POST', externalBody(f)), 201)).data);
  }

  async updateExternal(id: string, version: number, f: ExternalFields) {
    return toExternal((await ok(call(`/api/v1/ai/actions/${id}`, 'PUT', { ...externalBody(f), version }))).data);
  }

  async deleteExternal(id: string) {
    await ok(call(`/api/v1/ai/actions/${id}`, 'DELETE'), 204);
  }

  async rotateExternalSecret(id: string) {
    return toWithSecret((await ok(call(`/api/v1/ai/actions/${id}/rotate-secret`, 'POST'))).data);
  }

  async testExternal(id: string, input: Record<string, unknown>, identity: { phone?: string; identifier?: string }) {
    const r = (await ok(call(`/api/v1/ai/actions/${id}/test`, 'POST', { input, ...identity }))).data;
    const d = isRec(r) ? r : {};
    const p = isRec(d.problem) ? d.problem : null;
    return {
      ok: d.ok === true,
      status: str(d.status),
      durationMs: num(d.duration_ms),
      result: str(d.result),
      body: str(d.body),
      problem: p ? { field: str(p.field), code: str(p.code) } : null,
    } satisfies ExternalTestResult;
  }

  async listChoices(kind: 'teams' | 'conversation-attributes') {
    if (kind === 'teams') {
      return items((await ok(call('/api/v1/teams', 'GET'))).data).flatMap((d) => {
        const r = isRec(d) ? d : {};
        return typeof r.id === 'string' ? [{ value: r.id, label: str(r.name) || r.id }] : [];
      });
    }
    return items((await ok(call('/api/v1/attributes?model=conversation', 'GET'))).data).flatMap((d) => {
      const r = isRec(d) ? d : {};
      return typeof r.key === 'string' && r.key !== '' ? [{ value: r.key, label: str(r.name) || r.key }] : [];
    });
  }

  async listContactAttributes() {
    return items((await ok(call('/api/v1/attributes?model=contact', 'GET'))).data).flatMap((d) => {
      const r = isRec(d) ? d : {};
      return typeof r.key === 'string' && r.key !== '' ? [{ key: r.key, name: str(r.name) || r.key }] : [];
    });
  }

  async getAssistant() {
    return toAssistant((await ok(call('/api/v1/ai/assistant', 'GET'))).data);
  }

  async saveAssistant(a: Assistant) {
    return toAssistant((await ok(call('/api/v1/ai/assistant', 'PUT', assistantBody(a)))).data);
  }

  async testAssistant(
    a: Assistant,
    turns: AssistantTestTurn[],
    requestId: string,
    signal?: AbortSignal,
    memories: string[] = [],
  ) {
    const body = { assistant: assistantBody(a), turns, memories, request_id: requestId };
    return toAssistantTest((await ok(call('/api/v1/ai/assistant/test', 'POST', body, signal))).data);
  }
}
