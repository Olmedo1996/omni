// The AI foundation of a company (spec 0040): providers with their own keys, models with prices,
// which model each feature uses, limits, prompts and usage. Pure: no React, no fetch.

export const PROVIDER_KINDS = [
  'openai',
  'deepseek',
  'anthropic',
  'gemini',
  'groq',
  'mistral',
  'openrouter',
  'ollama',
  'openai_compatible',
] as const;
export type ProviderKind = (typeof PROVIDER_KINDS)[number];

/** The features with a model setting, in the order the settings show them. */
export const FEATURES = [
  'rewrite',
  'summary',
  'reply',
  'copilot',
  'classify',
  'tone',
  'embedding',
  'transcription',
  'vision',
] as const;
export type Feature = (typeof FEATURES)[number];

export type Purpose = 'chat' | 'embedding' | 'audio';

export const PROMPT_KEYS = [
  'improve',
  'fix',
  'friendly',
  'formal',
  'shorter',
  'reply',
  'summary',
  'copilot',
  'faq',
  'classify',
] as const;
export type PromptKey = (typeof PROMPT_KEYS)[number];

/** The ways to rewrite a draft, in the order the composer's menu shows them. */
export const REWRITE_STYLES = ['improve', 'fix', 'friendly', 'formal', 'shorter'] as const;
export type RewriteStyle = (typeof REWRITE_STYLES)[number];

export const USAGE_GROUPS = ['provider', 'model', 'feature', 'user'] as const;
export type UsageGroupBy = (typeof USAGE_GROUPS)[number];

/** Why a provider failed, as the backend names it. */
export type FailureReason =
  | 'invalid_key'
  | 'quota'
  | 'model_not_found'
  | 'rate_limited'
  | 'timeout'
  | 'bad_response'
  | 'unavailable'
  | 'private_network';

export const FAILURE_REASONS: readonly FailureReason[] = [
  'invalid_key',
  'quota',
  'model_not_found',
  'rate_limited',
  'timeout',
  'bad_response',
  'unavailable',
  'private_network',
];

export interface Provider {
  id: string;
  kind: ProviderKind;
  name: string;
  baseUrl: string;
  hasKey: boolean;
  keyLast4: string;
  lastError: FailureReason | null;
  lastErrorAt: Date | null;
  lastOkAt: Date | null;
  version: number;
}

/** What the admin gives for a provider. `apiKey` undefined keeps the stored key; '' removes it. */
export interface ProviderFields {
  kind: ProviderKind;
  name: string;
  baseUrl: string;
  apiKey?: string;
}

export interface Model {
  id: string;
  providerId: string;
  model: string;
  purpose: Purpose;
  /** USD per million tokens. */
  inputPrice: number;
  outputPrice: number;
  /** USD per minute of audio, for an audio model (spec 0054). */
  minutePrice: number;
  /** A chat model that also takes images (spec 0054). */
  vision: boolean;
  features: Feature[];
  version: number;
}

export interface ModelFields {
  providerId: string;
  model: string;
  purpose: Purpose;
  inputPrice: number;
  outputPrice: number;
  minutePrice: number;
  vision: boolean;
}

export interface Settings {
  enabled: boolean;
  models: Partial<Record<Feature, string>>;
  monthlyBudgetUsd: number | null;
  dailyCallsPerUser: number;
  /** Customers' audios are transcribed as they arrive (spec 0054). */
  autoTranscribe: boolean;
  /** Customers' images are read as they arrive (spec 0054). */
  autoReadImages: boolean;
  /** The tone of customers' messages is read as they arrive (spec 0058). */
  autoTone: boolean;
  /** An upset or urgent customer raises the conversation's priority (spec 0058). */
  toneRaisesPriority: boolean;
  /** 0 while the company never saved them. */
  version: number;
}

export interface Prompt {
  key: PromptKey;
  content: string;
  defaultContent: string;
  custom: boolean;
}

export interface UsageSummary {
  enabled: boolean;
  month: string;
  spentUsd: number;
  monthlyBudgetUsd: number | null;
  budgetReached: boolean;
  features: Record<Feature, boolean>;
  dailyCap: number;
  usedToday: number;
}

export interface UsageGroup {
  /** Provider name, "provider · model", feature, or a person's id ("automation", "deleted"). */
  key: string;
  calls: number;
  failed: number;
  inputTokens: number;
  outputTokens: number;
  costUsd: number;
  estimated: number;
  /** Seconds of audio transcribed (spec 0054). */
  audioSeconds: number;
}

export interface UsageReport {
  month: string;
  group: UsageGroupBy;
  items: UsageGroup[];
  total: UsageGroup;
}

/** A piece of the knowledge base a suggested reply leaned on (spec 0041). */
export interface ReplySource {
  sourceId: string;
  kind: 'article' | 'faq' | 'page' | 'pdf';
  title: string;
  url: string | null;
}

/** A suggested reply and its sources. */
export interface SuggestedReply {
  text: string;
  sources: ReplySource[];
}

/** The longest question the copilot takes (spec 0041). */
export const MAX_COPILOT_CHARS = 2000;

/** One message of the copilot chat: the person's question or the copilot's answer. */
export interface CopilotTurn {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  sources: ReplySource[];
  createdAt: Date;
}

/** A FAQ the AI wrote from a resolved conversation, for the person to review. */
export interface FaqProposal {
  question: string;
  answer: string;
}

export interface TestResult {
  ok: boolean;
  reason: FailureReason | null;
  models: string[];
}

export interface FieldProblem {
  field: string;
  code: string;
}

/** Only a local Ollama works without a key. */
export const needsKey = (k: ProviderKind) => k !== 'ollama';
/** The compatible kind has no address of its own. */
export const needsUrl = (k: ProviderKind) => k === 'openai_compatible';
/** Every kind takes an address (a proxy or a gateway); only these show the field from the start. */
export const showsUrl = (k: ProviderKind) => k === 'openai_compatible' || k === 'ollama';
/** The kinds that make embeddings. */
export const makesEmbeddings = (k: ProviderKind) =>
  k === 'openai' || k === 'gemini' || k === 'mistral' || k === 'ollama' || k === 'openai_compatible';

/** The purpose a feature's model needs. */
export const purposeOf = (f: Feature): Purpose =>
  f === 'embedding' ? 'embedding' : f === 'transcription' ? 'audio' : 'chat';

/** The kinds whose API transcribes audio (spec 0054). */
export const transcribesAudio = (k: ProviderKind) =>
  k === 'openai' || k === 'groq' || k === 'mistral' || k === 'openai_compatible';

/** What the AI read from a file of a conversation (spec 0054). */
export type ReadingStatus = 'pending' | 'running' | 'done' | 'failed' | 'skipped';

export type ReadingKind = 'transcript' | 'image';

export interface Reading {
  attachmentId: string;
  kind: ReadingKind;
  status: ReadingStatus;
  /** Why it failed or was skipped. */
  reason: string | null;
  text: string;
  language: string;
  seconds: number;
}

/** How much of a transcript shows before «Ver más». */
export const TRANSCRIPT_PREVIEW = 280;

/** The start of a long transcript, cut at a word. */
export function transcriptPreview(text: string): { text: string; cut: boolean } {
  const chars = [...text];
  if (chars.length <= TRANSCRIPT_PREVIEW) return { text, cut: false };
  const head = chars.slice(0, TRANSCRIPT_PREVIEW).join('');
  const space = head.lastIndexOf(' ');
  return { text: `${(space > TRANSCRIPT_PREVIEW * 0.8 ? head.slice(0, space) : head).trimEnd()}…`, cut: true };
}

/** The reasons a reading may be asked again with the button: the provider or the file failed. */
export const retriable = (r: Reading) =>
  r.status === 'failed' || (r.status === 'skipped' && r.reason !== 'no_speech' && r.reason !== 'no_content');

/** The kinds whose chat API takes images (spec 0054): all but DeepSeek. */
export const readsImages = (k: ProviderKind) => k !== 'deepseek';

/** The reading a file takes: a transcript for an audio, a reading for an image. */
export const readingKindOf = (fileKind: string): ReadingKind | null =>
  fileKind === 'audio' ? 'transcript' : fileKind === 'image' ? 'image' : null;

/** Minutes of audio, rounded up, for the usage screen. */
export const audioMinutes = (seconds: number) => Math.ceil(seconds / 60);

/** What part of the budget was spent, as a fraction; null without a budget. */
export function budgetShare(spent: number, budget: number | null): number | null {
  if (budget === null) return null;
  if (budget <= 0) return 1;
  return spent / budget;
}

/** Why the person cannot use the AI now, or null when they can. */
export type Unavailable = 'disabled' | 'budget' | 'daily';

export function unavailable(s: UsageSummary): Unavailable | null {
  if (!s.enabled) return 'disabled';
  if (s.budgetReached) return 'budget';
  if (s.dailyCap > 0 && s.usedToday >= s.dailyCap) return 'daily';
  return null;
}

/** The actions an agent sees: those whose feature has a model (the copilot also with the reply model). */
export function agentActions(s: UsageSummary | undefined): {
  rewrite: boolean;
  reply: boolean;
  summary: boolean;
  copilot: boolean;
} {
  if (!s?.enabled) return { rewrite: false, reply: false, summary: false, copilot: false };
  return {
    rewrite: s.features.rewrite,
    reply: s.features.reply,
    summary: s.features.summary,
    copilot: s.features.copilot || s.features.reply,
  };
}

/** The question a starter of the copilot sends, from its text; the answer of «Sugerir respuesta» is a reply to use. */
export const COPILOT_STARTERS = ['summary', 'reply', 'search'] as const;
export type CopilotStarter = (typeof COPILOT_STARTERS)[number];

/** Parses a price typed by the admin: a non-negative number with up to 6 decimals, or null. */
export function parsePrice(raw: string): number | null {
  const v = raw.trim().replace(',', '.');
  if (v === '') return 0;
  if (!/^\d{1,6}(\.\d{1,6})?$/.test(v)) return null;
  return Number(v);
}

/** Parses a budget in USD: empty is no budget; null when invalid. */
export function parseBudget(raw: string): number | null | undefined {
  const v = raw.trim().replace(',', '.');
  if (v === '') return null;
  if (!/^\d{1,7}(\.\d{1,2})?$/.test(v)) return undefined;
  return Number(v);
}

/** The month before or after a YYYY-MM month. */
export function shiftMonth(month: string, by: number): string {
  const [y, m] = month.split('-').map(Number);
  const d = new Date(Date.UTC(y ?? 2000, (m ?? 1) - 1 + by, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`;
}

/** A new id for a request, so a retry counts once. */
export const requestId = () => crypto.randomUUID();

/** The assistant that answers customers when a rule hands it a conversation (spec 0048). */
export interface Assistant {
  enabled: boolean;
  name: string;
  guidelines: string;
  guardrails: string;
  handoffMessage: string;
  /** A chat model; null uses the model of «Sugerir respuesta». */
  modelId: string | null;
  maxReplies: number;
  /** Spec 0064: which resolved conversations the AI learns memories from. */
  memorySource: MemorySource;
  /** What the AI must not remember, in the admin's words. */
  memoryAvoid: string;
  /** The keys of the contact attributes the assistant and the copilot read. */
  contactAttributes: string[];
  /** What it may do besides answering (spec 0064 §4.2). */
  actions: AssistantActions;
  /** False while the company never saved it. */
  configured: boolean;
  version: number;
}

export const ASSISTANT_LIMITS = {
  name: 60,
  rules: 2000,
  handoff: 500,
  minReplies: 1,
  maxReplies: 20,
  memoryAvoid: 1000,
  contactAttributes: 20,
  testMemories: 30,
} as const;

/** Spec 0064: none learns nothing, assistant only from conversations the AI answered, all from every one. */
export const MEMORY_SOURCES = ['none', 'assistant', 'all'] as const;
export type MemorySource = (typeof MEMORY_SOURCES)[number];

/** What the assistant may do besides answering (spec 0064 §4.2); each off until turned on. */
export interface AssistantActions {
  labels: { enabled: boolean; allowed: string[] };
  priority: { enabled: boolean };
  contactFields: { enabled: boolean };
  conversationAttributes: { enabled: boolean; allowed: string[] };
  teams: { enabled: boolean; allowed: { teamId: string; when: string }[] };
  resolve: { enabled: boolean; message: string };
  handoffNote: { enabled: boolean };
}

export const NO_ACTIONS: AssistantActions = {
  labels: { enabled: false, allowed: [] },
  priority: { enabled: false },
  contactFields: { enabled: false },
  conversationAttributes: { enabled: false, allowed: [] },
  teams: { enabled: false, allowed: [] },
  resolve: { enabled: false, message: '' },
  handoffNote: { enabled: true },
};

export const ACTION_LIMITS = {
  labels: 50,
  label: 32,
  attributes: 20,
  teams: 20,
  when: 200,
  resolveMessage: 500,
} as const;

/** What a turn on the actions needs before it can be saved: a list or a goodbye. */
export function actionProblems(a: AssistantActions): Array<'labels' | 'attributes' | 'teams' | 'resolve'> {
  const out: Array<'labels' | 'attributes' | 'teams' | 'resolve'> = [];
  if (a.labels.enabled && a.labels.allowed.length === 0) out.push('labels');
  if (a.conversationAttributes.enabled && a.conversationAttributes.allowed.length === 0) out.push('attributes');
  if (a.teams.enabled && a.teams.allowed.length === 0) out.push('teams');
  if (a.resolve.enabled && a.resolve.message.trim() === '') out.push('resolve');
  return out;
}

/** An action the assistant would take in the test chat (spec 0064); nothing changes. */
export interface AssistantTestAction {
  kind: 'label' | 'priority' | 'contact' | 'attribute' | 'team' | 'resolve' | 'note' | 'external';
  name: string;
  /** An external action that reads is called for real (done, failed); one that changes is simulated. */
  outcome: 'simulated' | 'refused' | 'done' | 'failed';
  /** What the AI read of an external action, or the question it would ask. */
  result: string;
}

/** A team or a conversation attribute to choose: its id or key and its name. */
export interface Choice {
  value: string;
  label: string;
}

/** A contact attribute the assistant may read: its key and its name. */
export interface ContactAttributeChoice {
  key: string;
  name: string;
}

/** Why the assistant hands a conversation over in the test chat. */
export type HandoffReason = 'no_answer' | 'asked_human' | 'team' | 'action_failed';

/** One turn of the test chat. */
export interface AssistantTestTurn {
  role: 'customer' | 'assistant';
  text: string;
}

/** What the assistant would do with the test chat. */
export type AssistantTestResult =
  | { action: 'reply'; text: string; sources: ReplySource[]; costUsd: number; actions: AssistantTestAction[] }
  | {
      action: 'handoff';
      reason: HandoffReason;
      sources: ReplySource[];
      costUsd: number;
      actions: AssistantTestAction[];
    };

/** The test chat keeps the newest turns the backend accepts. */
export const MAX_TEST_TURNS = 20;

/** The fields of the assistant that the form shows as invalid, in the order of the form. */
export function assistantProblems(
  a: Assistant,
): Array<'name' | 'guidelines' | 'guardrails' | 'handoffMessage' | 'maxReplies'> {
  const out: Array<'name' | 'guidelines' | 'guardrails' | 'handoffMessage' | 'maxReplies'> = [];
  const n = a.name.trim().length;
  if (n === 0 || n > ASSISTANT_LIMITS.name) out.push('name');
  if (a.guidelines.length > ASSISTANT_LIMITS.rules) out.push('guidelines');
  if (a.guardrails.length > ASSISTANT_LIMITS.rules) out.push('guardrails');
  const h = a.handoffMessage.trim().length;
  if (h === 0 || h > ASSISTANT_LIMITS.handoff) out.push('handoffMessage');
  if (
    !Number.isInteger(a.maxReplies) ||
    a.maxReplies < ASSISTANT_LIMITS.minReplies ||
    a.maxReplies > ASSISTANT_LIMITS.maxReplies
  )
    out.push('maxReplies');
  return out;
}

/** The test chat with the customer's new line, keeping the newest turns. */
export function withTurn(turns: AssistantTestTurn[], turn: AssistantTestTurn): AssistantTestTurn[] {
  return [...turns, turn].slice(-MAX_TEST_TURNS);
}

// Spec 0064 §4.3: the external actions of the assistant, calls to the company's systems.

export type ExternalMethod = 'GET' | 'POST';
export type ExternalAuthKind = 'none' | 'bearer' | 'header' | 'basic';
export type ExternalIdentity = 'none' | 'phone' | 'identifier';
export type ExternalParamType = 'text' | 'number' | 'boolean';

export interface ExternalParam {
  name: string;
  type: ExternalParamType;
  description: string;
  required: boolean;
}

export interface ExternalHeader {
  name: string;
  value: string;
}

/** What the admin writes. credential null keeps the saved one. */
export interface ExternalFields {
  name: string;
  description: string;
  method: ExternalMethod;
  url: string;
  authKind: ExternalAuthKind;
  authHeader: string;
  credential: string | null;
  headers: ExternalHeader[];
  params: ExternalParam[];
  identity: ExternalIdentity;
  body: string;
  fields: string[];
  enabled: boolean;
}

export interface ExternalAction extends Omit<ExternalFields, 'credential'> {
  id: string;
  hasCredential: boolean;
  version: number;
  lastCalledAt: Date | null;
  lastStatus: string;
}

/** A new action, or a new secret: shown this once. */
export interface ExternalWithSecret {
  action: ExternalAction;
  secret: string;
}

export interface ExternalTestResult {
  ok: boolean;
  status: string;
  durationMs: number;
  result: string;
  body: string;
  problem: { field: string; code: string } | null;
}

export const EXTERNAL_LIMITS = {
  actions: 20,
  name: 60,
  description: 500,
  url: 2048,
  headers: 8,
  params: 10,
  body: 4000,
  fields: 20,
} as const;

export const emptyExternal = (): ExternalFields => ({
  name: '',
  description: '',
  method: 'GET',
  url: 'https://',
  authKind: 'none',
  authHeader: '',
  credential: null,
  headers: [],
  params: [],
  identity: 'none',
  body: '',
  fields: [],
  enabled: true,
});

export const toExternalFields = (a: ExternalAction): ExternalFields => ({ ...a, credential: null });

const PARAM_NAME = /^[a-z][a-z0-9_]{0,31}$/;
const PLACEHOLDER = /\{\{\s*([a-z][a-z0-9_.]{0,47})\s*\}\}/g;

/** The placeholders of a text: {{name}}. */
export function placeholders(text: string): string[] {
  return [...text.matchAll(PLACEHOLDER)].map((m) => m[1] ?? '');
}

export type ExternalProblem =
  | 'name'
  | 'description'
  | 'url'
  | 'placeholder'
  | 'identity'
  | 'authHeader'
  | 'credential'
  | 'params'
  | 'body';

/** What the form shows as invalid before saving; the backend checks everything again. */
export function externalProblems(f: ExternalFields, hasCredential: boolean): ExternalProblem[] {
  const out: ExternalProblem[] = [];
  const n = f.name.trim().length;
  if (n === 0 || n > EXTERNAL_LIMITS.name) out.push('name');
  const d = f.description.trim().length;
  if (d === 0 || d > EXTERNAL_LIMITS.description) out.push('description');
  if (!/^https?:\/\/[^\s/]+/.test(f.url.trim())) out.push('url');
  const names = f.params.map((p) => p.name.trim());
  if (names.some((x) => !PARAM_NAME.test(x)) || new Set(names).size !== names.length) out.push('params');
  const used = [...placeholders(f.url), ...(f.method === 'POST' ? placeholders(f.body) : [])];
  for (const u of used) {
    if (u === 'contact.phone' || u === 'contact.identifier') {
      const need = u === 'contact.phone' ? 'phone' : 'identifier';
      if (f.identity !== need && !out.includes('identity')) out.push('identity');
    } else if (!names.includes(u) && !out.includes('placeholder')) out.push('placeholder');
  }
  if (f.authKind === 'header' && f.authHeader.trim() === '') out.push('authHeader');
  if (f.authKind !== 'none' && !hasCredential && !f.credential) out.push('credential');
  if (f.body.length > EXTERNAL_LIMITS.body) out.push('body');
  return out;
}

/** The leaf paths of a JSON answer, to choose what the AI reads (order.status, items.0.name). */
export function jsonPaths(text: string, max = 50): string[] {
  let doc: unknown;
  try {
    doc = JSON.parse(text);
  } catch {
    return [];
  }
  const out: string[] = [];
  const walk = (v: unknown, path: string) => {
    if (out.length >= max) return;
    if (Array.isArray(v)) {
      v.slice(0, 3).forEach((x, i) => {
        walk(x, path ? `${path}.${i}` : String(i));
      });
    } else if (typeof v === 'object' && v !== null) {
      for (const [k, x] of Object.entries(v)) {
        if (/^[A-Za-z0-9_-]+$/.test(k)) walk(x, path ? `${path}.${k}` : k);
      }
    } else if (path) {
      out.push(path);
    }
  };
  walk(doc, '');
  return out;
}
