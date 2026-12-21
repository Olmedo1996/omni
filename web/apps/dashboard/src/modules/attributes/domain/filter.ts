// The filter of the inbox and of the contacts list (spec 0038 §5.8): conditions on different fields
// must all hold, the values of one condition are alternatives. It travels in the address as JSON.

import type { AttributeDefinition, AttributeType } from './attribute';

export const OPS = [
  'is',
  'is_not',
  'contains',
  'gt',
  'lt',
  'between',
  'before_days',
  'within_days',
  'set',
  'not_set',
] as const;
export type Op = (typeof OPS)[number];

export interface Condition {
  field: string;
  op: Op;
  values: string[];
}

export interface Filter {
  conditions: Condition[];
}

export type ListType = 'conversation' | 'contact';

export const MAX_CONDITIONS = 15;
export const MAX_VALUES = 50;
export const PRIORITY_WORDS = ['none', 'low', 'medium', 'high', 'urgent'] as const;
export const SLA_WORDS = ['at_risk', 'breached'] as const;

/** What a field holds, which decides its operators and the control of its values. */
export type FieldKind =
  | 'inbox'
  | 'person'
  | 'team'
  | 'priority'
  | 'tag'
  | 'sla'
  | 'time'
  | 'bool'
  | 'channel'
  | AttributeType;

export interface FieldInfo {
  field: string;
  kind: FieldKind;
  /** The attribute behind an attr. field. */
  attribute?: AttributeDefinition;
  /** Whether the attribute is the contact's, on the conversations list. */
  ofContact?: boolean;
}

const OPS_BY_KIND: Record<FieldKind, readonly Op[]> = {
  inbox: ['is', 'is_not'],
  person: ['is', 'is_not'],
  team: ['is', 'is_not'],
  priority: ['is', 'is_not'],
  tag: ['is', 'is_not'],
  sla: ['is'],
  time: ['within_days', 'before_days', 'gt', 'lt', 'between'],
  bool: ['is'],
  channel: ['is', 'is_not'],
  text: ['contains', 'is', 'is_not', 'set', 'not_set'],
  link: ['contains', 'is', 'is_not', 'set', 'not_set'],
  number: ['is', 'is_not', 'gt', 'lt', 'between', 'set', 'not_set'],
  date: ['is', 'gt', 'lt', 'between', 'within_days', 'before_days', 'set', 'not_set'],
  list: ['is', 'is_not', 'set', 'not_set'],
  checkbox: ['is', 'set', 'not_set'],
};

export function opsFor(kind: FieldKind): readonly Op[] {
  return OPS_BY_KIND[kind];
}

/** How many values an operator takes: none, one, two or any number (at least one). */
export function valueCount(op: Op): 0 | 1 | 2 | 'many' {
  switch (op) {
    case 'set':
    case 'not_set':
      return 0;
    case 'between':
      return 2;
    case 'gt':
    case 'lt':
    case 'before_days':
    case 'within_days':
      return 1;
    default:
      return 'many';
  }
}

/** Fields whose single "is" takes one value even though "is" usually takes many. */
function singleValue(kind: FieldKind): boolean {
  return kind === 'bool' || kind === 'checkbox' || kind === 'date';
}

/** The fields one can filter by, standard ones first, then the attributes by name. */
export function fieldsOf(
  type: ListType,
  attributes: readonly AttributeDefinition[],
  contactAttributes: readonly AttributeDefinition[] = [],
): FieldInfo[] {
  const byName = (a: AttributeDefinition, b: AttributeDefinition) => a.name.localeCompare(b.name);
  const attr = (d: AttributeDefinition, ofContact: boolean): FieldInfo => ({
    field: `${ofContact ? 'contact.' : ''}attr.${d.key}`,
    kind: d.type,
    attribute: d,
    ofContact,
  });
  if (type === 'contact') {
    return [
      { field: 'created_at', kind: 'time' },
      { field: 'blocked', kind: 'bool' },
      { field: 'channel', kind: 'channel' },
      ...[...attributes].sort(byName).map((d) => attr(d, false)),
    ];
  }
  return [
    { field: 'inbox', kind: 'inbox' },
    { field: 'assignee', kind: 'person' },
    { field: 'team', kind: 'team' },
    { field: 'priority', kind: 'priority' },
    { field: 'tag', kind: 'tag' },
    { field: 'sla', kind: 'sla' },
    { field: 'created_at', kind: 'time' },
    { field: 'last_activity_at', kind: 'time' },
    ...[...attributes].sort(byName).map((d) => attr(d, false)),
    ...[...contactAttributes].sort(byName).map((d) => attr(d, true)),
  ];
}

const isOp = (v: unknown): v is Op => (OPS as readonly unknown[]).includes(v);

/** Reads a filter from the address; null when it is missing or not a filter. */
export function decodeFilter(raw: string | undefined | null): Filter | null {
  if (!raw) return null;
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof data !== 'object' || data === null || !Array.isArray((data as { conditions?: unknown }).conditions)) {
    return null;
  }
  const conditions: Condition[] = [];
  for (const c of (data as { conditions: unknown[] }).conditions.slice(0, MAX_CONDITIONS)) {
    if (typeof c !== 'object' || c === null) continue;
    const { field, op, values } = c as Record<string, unknown>;
    if (typeof field !== 'string' || !field || !isOp(op)) continue;
    const vs = Array.isArray(values) ? values.filter((v): v is string => typeof v === 'string') : [];
    conditions.push({ field, op, values: vs.slice(0, MAX_VALUES) });
  }
  return conditions.length > 0 ? { conditions } : null;
}

/** The filter as it goes in the address and to the server; undefined when it has no condition. */
export function encodeFilter(f: Filter | null): string | undefined {
  if (!f || f.conditions.length === 0) return undefined;
  return JSON.stringify({ conditions: f.conditions.map(({ field, op, values }) => ({ field, op, values })) });
}

/** Whether a condition has the values its operator needs. */
export function isComplete(c: Condition, kind: FieldKind): boolean {
  const n = valueCount(c.op);
  if (n === 0) return c.values.length === 0;
  const filled = c.values.filter((v) => v.trim() !== '');
  if (filled.length !== c.values.length) return false;
  if (n === 'many') return singleValue(kind) ? filled.length === 1 : filled.length >= 1;
  return filled.length === n;
}

/**
 * Drops the conditions on attributes that no longer exist (spec 0038 §4): a view that uses one
 * says so and works without it. `dropped` counts them.
 */
export function prune(f: Filter, fields: readonly FieldInfo[]): { filter: Filter; dropped: number } {
  const known = new Set(fields.map((x) => x.field));
  const conditions = f.conditions.filter((c) => known.has(c.field) || !c.field.includes('attr.'));
  return { filter: { conditions }, dropped: f.conditions.length - conditions.length };
}

/** Whether two filters ask the same, condition by condition. */
export function sameFilter(a: Filter | null, b: Filter | null): boolean {
  return encodeFilter(a) === encodeFilter(b);
}

/** A filter without the condition at `index`; null when none is left. */
export function without(f: Filter, index: number): Filter | null {
  const conditions = f.conditions.filter((_, i) => i !== index);
  return conditions.length > 0 ? { conditions } : null;
}
