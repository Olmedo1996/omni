// Automation rules (spec 0031): what a rule hears, the typed conditions it checks and the
// actions it takes. Pure data and rules: no React, no HTTP.

export const EVENTS = [
  'conversation_created',
  'message_received',
  'conversation_assigned',
  'conversation_resolved',
  'conversation_reopened',
  // Spec 0034: a target of an SLA was missed.
  'sla_missed',
  // Spec 0042: a customer answered the satisfaction survey.
  'csat_received',
  // Spec 0075: the AI read the customer's tone again and it changed.
  'tone_changed',
  // Spec 0077: a person moved a deal of the conversation to another stage.
  'deal_stage_changed',
  // Spec 0052: nobody of the team answered, or the customer did not answer, for a while.
  'no_team_reply',
  'no_customer_reply',
] as const;
export type AutomationEvent = (typeof EVENTS)[number];

/** The two events that wait (spec 0052): their rules carry a wait of 10 minutes to 30 days. */
export const eventWaits = (e: AutomationEvent) => e === 'no_team_reply' || e === 'no_customer_reply';

export const WAIT_LIMITS = { min: 10, max: 43200 } as const;
export const WAIT_UNITS = ['minutes', 'hours', 'days'] as const;
export type WaitUnit = (typeof WAIT_UNITS)[number];
const UNIT_MINUTES: Record<WaitUnit, number> = { minutes: 1, hours: 60, days: 1440 };

/** A wait in the biggest unit that divides it: 1440 is 1 day, 90 is 90 minutes. */
export function splitWait(minutes: number): { value: number; unit: WaitUnit } {
  if (minutes % 1440 === 0) return { value: minutes / 1440, unit: 'days' };
  if (minutes % 60 === 0) return { value: minutes / 60, unit: 'hours' };
  return { value: minutes, unit: 'minutes' };
}

export const waitMinutes = (value: number, unit: WaitUnit) => Math.round(value * UNIT_MINUTES[unit]);

/** Whether a wait in minutes is one the backend accepts. */
export const validWait = (m: number) => Number.isInteger(m) && m >= WAIT_LIMITS.min && m <= WAIT_LIMITS.max;

export type Match = 'all' | 'any';

export const CONDITION_FIELDS = [
  'message.text',
  'message.has_files',
  // Spec 0062: the title of the option the message chose.
  'message.chosen_option',
  'inbox',
  'channel',
  'status',
  'priority',
  'tags',
  'assignee',
  'team',
  'contact.name',
  'contact.email',
  'contact.phone',
  'business_hours',
  'first_conversation',
  'sla_target',
  'csat_rating',
  // Spec 0075: the customer's tone as the AI last read it.
  'tone',
  // Spec 0077: the stage the deal moved to, only with deal_stage_changed.
  'deal_stage',
] as const;
export type ConditionField = (typeof CONDITION_FIELDS)[number];

export const OPERATORS = [
  'contains_any',
  'contains_none',
  'starts_with',
  'contains',
  'is',
  'in',
  'not_in',
  'has_any',
  'has_none',
  'none',
  'present',
  'absent',
] as const;
export type Operator = (typeof OPERATORS)[number];

/**
 * What the values of an operator are. words: free texts (one or more); one: exactly one text;
 * inboxes, people, teams: ids of the company; a list name: some of a closed list; bool and hours:
 * one of two choices; none: no value.
 */
export type ValueKind =
  | 'none'
  | 'words'
  | 'one'
  | 'tags'
  | 'inboxes'
  | 'people'
  | 'teams'
  | 'channels'
  | 'statuses'
  | 'priorities'
  | 'bool'
  | 'hours'
  | 'slaTargets'
  | 'ratings'
  | 'tones'
  | 'stages';

export const CHANNELS = ['whatsapp', 'telegram', 'messenger', 'instagram', 'webchat', 'simulator'] as const;
export const STATUSES = ['open', 'pending', 'snoozed', 'resolved'] as const;
export const PRIORITIES = ['none', 'low', 'medium', 'high', 'urgent'] as const;
export type Priority = (typeof PRIORITIES)[number];
export const SLA_TARGETS = ['first_response', 'next_response', 'resolution'] as const;
export const CSAT_RATINGS = ['1', '2', '3', '4', '5'] as const;
export const TONES = ['positive', 'neutral', 'negative', 'urgent'] as const;

const contact: Partial<Record<Operator, ValueKind>> = {
  contains: 'one',
  starts_with: 'one',
  present: 'none',
  absent: 'none',
};

/** The operators of each field and the kind of their values, as the backend checks them (§5.2). */
export const FIELD_OPS: Record<ConditionField, Partial<Record<Operator, ValueKind>>> = {
  'message.text': { contains_any: 'words', contains_none: 'words', starts_with: 'words' },
  'message.has_files': { is: 'bool' },
  'message.chosen_option': { in: 'words', present: 'none', absent: 'none' },
  inbox: { in: 'inboxes', not_in: 'inboxes' },
  channel: { in: 'channels' },
  status: { in: 'statuses' },
  priority: { in: 'priorities' },
  tags: { has_any: 'tags', has_none: 'tags' },
  assignee: { in: 'people', none: 'none' },
  team: { in: 'teams', none: 'none' },
  'contact.name': contact,
  'contact.email': contact,
  'contact.phone': contact,
  business_hours: { is: 'hours' },
  first_conversation: { is: 'bool' },
  sla_target: { in: 'slaTargets' },
  csat_rating: { in: 'ratings' },
  tone: { in: 'tones', not_in: 'tones', absent: 'none' },
  deal_stage: { in: 'stages', not_in: 'stages' },
};

/**
 * The fields a rule of the event may test: the message only exists for message_received, and the
 * missed target only for sla_missed (spec 0034), the rating only for csat_received (spec 0042),
 * the stage of a deal only for deal_stage_changed (spec 0077).
 */
export function fieldsFor(event: AutomationEvent): ConditionField[] {
  return CONDITION_FIELDS.filter(
    (f) =>
      (event === 'message_received' || !f.startsWith('message.')) &&
      (event === 'sla_missed' || f !== 'sla_target') &&
      (event === 'csat_received' || f !== 'csat_rating') &&
      (event === 'deal_stage_changed' || f !== 'deal_stage'),
  );
}

export const opsOf = (field: ConditionField) => Object.keys(FIELD_OPS[field]) as Operator[];
export const valueKind = (field: ConditionField, op: Operator): ValueKind => FIELD_OPS[field][op] ?? 'none';

export interface Condition {
  field: ConditionField;
  op: Operator;
  values: string[];
}

export interface Group {
  match: Match;
  conditions: Condition[];
}

export interface Conditions extends Group {
  groups: Group[];
}

/** A new condition of the field, with its first operator and the default value of its kind. */
export function blankCondition(field: ConditionField): Condition {
  const op = opsOf(field)[0] as Operator;
  const kind = valueKind(field, op);
  return { field, op, values: kind === 'bool' ? ['true'] : kind === 'hours' ? ['outside'] : [] };
}

export const ACTION_TYPES = [
  'send_message',
  'add_note',
  'add_tags',
  'remove_tags',
  'set_priority',
  'set_team',
  'assign',
  'unassign',
  'auto_assign',
  'resolve',
  'snooze',
  // Spec 0034: applies an SLA policy.
  'apply_sla',
  // Spec 0040: the AI chooses existing tags and a priority, in a job after the rule.
  'ai_classify',
  // Spec 0048: the AI assistant answers the customer until it hands the conversation over.
  'ai_assist',
  // Spec 0063: a published flow attends the conversation.
  'start_flow',
] as const;
export type ActionType = (typeof ACTION_TYPES)[number];

export interface Action {
  type: ActionType;
  body?: string;
  tags?: string[];
  priority?: Priority;
  /** set_team: null takes it out of its team. */
  teamId?: string | null;
  userId?: string | null;
  /** snooze: hours, unless until is next_opening. */
  hours?: number;
  until?: 'next_opening';
  /** apply_sla: the policy. */
  policyId?: string | null;
  /** start_flow: the published flow (spec 0063). */
  flowId?: string | null;
  /** send_message: choices for the contact (spec 0062); the body then has at most 1024 characters. */
  options?: ActionOptions | null;
}

export interface ActionOptions {
  items: Array<{ title: string; description: string }>;
  listButton?: string;
}

export const actionHasText = (t: ActionType) => t === 'send_message' || t === 'add_note';

export function blankAction(type: ActionType): Action {
  switch (type) {
    case 'send_message':
    case 'add_note':
      return { type, body: '' };
    case 'add_tags':
    case 'remove_tags':
      return { type, tags: [] };
    case 'set_priority':
      return { type, priority: 'high' };
    case 'set_team':
      return { type, teamId: null };
    case 'assign':
      return { type, userId: null };
    case 'snooze':
      return { type, hours: 24 };
    case 'apply_sla':
      return { type, policyId: null };
    case 'start_flow':
      return { type, flowId: null };
    default:
      return { type };
  }
}

/** The actions «Atender con IA» cannot go with: the assistant attends a pending conversation with nobody on it. */
const ASSIST_CONFLICTS: readonly ActionType[] = ['resolve', 'snooze', 'assign', 'auto_assign'];

/** Whether the actions hand the conversation to the assistant and also give it to someone or close it. */
export function assistConflict(actions: readonly Action[]): boolean {
  return actions.some((a) => a.type === 'ai_assist') && actions.some((a) => ASSIST_CONFLICTS.includes(a.type));
}

/** The actions «Iniciar flujo» cannot go with: the flow attends a pending conversation with nobody on it (spec 0063). */
const FLOW_CONFLICTS: readonly ActionType[] = ['resolve', 'snooze', 'assign', 'auto_assign', 'ai_assist'];

/** Whether the actions start a flow and also give the conversation to someone, close it or hand it to the AI. */
export function flowConflict(actions: readonly Action[]): boolean {
  return actions.some((a) => a.type === 'start_flow') && actions.some((a) => FLOW_CONFLICTS.includes(a.type));
}

export interface RuleFields {
  name: string;
  description: string;
  event: AutomationEvent;
  /** The wait of the two waiting events, in minutes; null for the others (spec 0052). */
  waitMinutes: number | null;
  conditions: Conditions;
  actions: Action[];
  stopAfterMatch: boolean;
}

export interface Rule extends RuleFields {
  id: string;
  position: number;
  active: boolean;
  /** A condition or action names an inbox, person or team that no longer exists. */
  broken: boolean;
  lastActedAt: Date | null;
  version: number;
  updatedAt: Date;
}

export const OUTCOMES = ['acted', 'no_match', 'skipped_loop', 'skipped_depth', 'skipped_rate'] as const;
export type Outcome = (typeof OUTCOMES)[number];

export interface ActionResult {
  index: number;
  type: ActionType;
  /** queued: an AI classification waiting for its job (spec 0040). */
  result: 'applied' | 'unchanged' | 'skipped' | 'queued';
  reason: string | null;
}

export interface Run {
  id: string;
  event: AutomationEvent;
  conversationId: string;
  conversationNumber: number;
  ruleVersion: number;
  depth: number;
  outcome: Outcome;
  actions: ActionResult[];
  createdAt: Date;
}

export interface RunsPage {
  items: Run[];
  next: string | null;
}

export interface TestResult {
  sample: number;
  matched: number;
  items: { conversationId: string; number: number; contactName: string }[];
}

export type DayMode = 'closed' | 'all_day' | 'range';

export interface Day {
  mode: DayMode;
  opens: string;
  closes: string;
}

/** Business hours and automatic replies of an inbox (§5.7). hours is empty (always open) or seven days, Sunday first. */
export interface AutoReplies {
  timeZone: string;
  hours: Day[];
  greeting: string;
  outOfOffice: string;
  /** Spec 0082: hours without activity before the inbox resolves a conversation (0 = off). */
  autoResolveHours: number;
  autoResolveMessage: string;
  /** Also close those whose contact waits for a reply. */
  autoResolveWaiting: boolean;
  version: number;
}

/** The longest idle time before the automatic close: 90 days. */
export const MAX_AUTO_RESOLVE_HOURS = 2160;

export type IdleUnit = 'hours' | 'days';

/** How an idle time reads best: in days when it is whole days. */
export function idleAmount(hours: number): { amount: number; unit: IdleUnit } {
  return hours > 0 && hours % 24 === 0 ? { amount: hours / 24, unit: 'days' } : { amount: hours, unit: 'hours' };
}

/** The idle time in hours, or null when out of range. */
export function idleHours(amount: number, unit: IdleUnit): number | null {
  const h = unit === 'days' ? amount * 24 : amount;
  return Number.isInteger(h) && h >= 1 && h <= MAX_AUTO_RESOLVE_HOURS ? h : null;
}

/** Monday to Friday 9 to 18, the weekend closed: the starting point when hours are turned on. */
export function defaultWeek(): Day[] {
  return Array.from({ length: 7 }, (_, i) =>
    i === 0 || i === 6 ? { mode: 'closed', opens: '', closes: '' } : { mode: 'range', opens: '09:00', closes: '18:00' },
  );
}

export const LIMITS = { name: 80, description: 500, conditions: 20, actions: 10, body: 4096, tags: 10, reply: 1000 };

/** How many conditions the rule has, groups included. */
export const conditionCount = (c: Conditions) =>
  c.conditions.length + c.groups.reduce((n, g) => n + g.conditions.length, 0);

/** Tags written as «a, b, c», trimmed, lower case and without empties. */
export const parseList = (s: string, max = 20) =>
  s
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)
    .slice(0, max);

/** The variables a text of a rule may use, the same as canned replies (spec 0024 §5.3). */
export const VARIABLES = [
  'contact.name',
  'contact.first_name',
  'contact.email',
  'contact.phone',
  'agent.name',
  'inbox.name',
  'conversation.number',
] as const;
