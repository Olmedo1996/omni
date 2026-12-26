// Custom attributes (spec 0038): the definitions a company adds to contacts and conversations, and
// how a value of each type is shown and read back from a control. Pure: no React, no HTTP.

export const MODELS = ['contact', 'conversation'] as const;
export type AttributeModel = (typeof MODELS)[number];

export const TYPES = ['text', 'number', 'date', 'list', 'checkbox', 'link'] as const;
export type AttributeType = (typeof TYPES)[number];

export interface AttributeOption {
  id: string;
  label: string;
}

export interface AttributeDefinition {
  id: string;
  model: AttributeModel;
  key: string;
  name: string;
  type: AttributeType;
  description: string;
  options: AttributeOption[];
  /** Spec 0053: a conversation with it empty cannot be resolved, in these inboxes (empty = all). */
  requiredToResolve: boolean;
  resolveInboxIds: string[];
  version: number;
}

/** The values of a contact or a conversation: key → number, boolean or string (a list holds the option id). */
export type AttributeValues = Record<string, unknown>;

/** What a save sends: keys to set and keys to remove; the others stay as they are. */
export interface ValuesChange {
  set: Record<string, string | number | boolean>;
  unset: string[];
}

/** The fields of a new attribute. */
export interface NewAttribute {
  model: AttributeModel;
  key: string;
  name: string;
  type: AttributeType;
  description: string;
  /** The labels of a list, in order. */
  options: string[];
  requiredToResolve: boolean;
  resolveInboxIds: string[];
}

/** What can change once created: the key and the type never do. An option without id is new. */
export interface AttributeChanges {
  name: string;
  description: string;
  options: { id?: string; label: string }[];
  requiredToResolve: boolean;
  resolveInboxIds: string[];
}

export const LIMITS = { key: 40, name: 60, description: 500, option: 60, options: 50, text: 500 } as const;

/** The standard fields of each model: an attribute cannot take their key (spec 0038 §5). */
const RESERVED: Record<AttributeModel, ReadonlySet<string>> = {
  contact: new Set([
    'id',
    'name',
    'email',
    'phone',
    'blocked',
    'deleted',
    'created_at',
    'updated_at',
    'channel',
    'identities',
    'notes',
    'version',
  ]),
  conversation: new Set([
    'id',
    'number',
    'status',
    'priority',
    'assignee',
    'assignee_id',
    'inbox',
    'inbox_id',
    'team',
    'team_id',
    'tag',
    'tags',
    'sla',
    'contact',
    'contact_id',
    'created_at',
    'updated_at',
    'last_activity_at',
    'unread',
    'snoozed_until',
    'version',
  ]),
};

const KEY = /^[a-z][a-z0-9_]*$/;

/** A key proposed from the name: «Número de pedido» → numero_pedido. */
export function keyFromName(name: string): string {
  const words = name
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ' ')
    .trim()
    .split(' ')
    .filter((w) => w && !['de', 'del', 'la', 'el', 'los', 'las', 'the', 'of', 'a'].includes(w));
  let key = words.join('_').replace(/^[0-9_]+/, '');
  if (key.length > LIMITS.key) key = key.slice(0, LIMITS.key).replace(/_+$/, '');
  return key;
}

export type KeyProblem = 'required' | 'invalid' | 'reserved' | 'too_long';

/** Why a key cannot be used, or null. */
export function keyProblem(model: AttributeModel, key: string): KeyProblem | null {
  if (!key) return 'required';
  if (key.length > LIMITS.key) return 'too_long';
  if (!KEY.test(key)) return 'invalid';
  return RESERVED[model].has(key) ? 'reserved' : null;
}

/** Whether a value counts as empty: nothing, or a blank string. */
export function isEmpty(v: unknown): boolean {
  return v === undefined || v === null || (typeof v === 'string' && v.trim() === '');
}

/** The label of an option of a list, or null when the value names none. */
export function optionLabel(def: AttributeDefinition, v: unknown): string | null {
  return def.options.find((o) => o.id === v)?.label ?? null;
}

/** The value as the text of an input: what the control starts with. */
export function inputText(def: AttributeDefinition, v: unknown): string {
  if (isEmpty(v)) return '';
  if (def.type === 'checkbox') return v === true ? 'true' : 'false';
  return String(v);
}

export type ValueProblem = 'number' | 'date' | 'link' | 'too_long' | 'option';

/**
 * Reads what a control holds into the value to save. Empty removes the value (null). A problem
 * is the client's own check; the server checks again.
 */
export function readInput(
  def: AttributeDefinition,
  text: string,
): { value: string | number | boolean | null } | { problem: ValueProblem } {
  const s = text.trim();
  if (s === '') return { value: null };
  switch (def.type) {
    case 'number': {
      if (!/^-?\d{1,15}(\.\d+)?$/.test(s)) return { problem: 'number' };
      return { value: Number(s) };
    }
    case 'date':
      return /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(Date.parse(`${s}T00:00:00Z`))
        ? { value: s }
        : { problem: 'date' };
    case 'checkbox':
      return { value: s === 'true' };
    case 'list':
      return def.options.some((o) => o.id === s) ? { value: s } : { problem: 'option' };
    case 'link':
      if (s.length > LIMITS.text) return { problem: 'too_long' };
      return /^https:\/\/[^\s/$.?#].[^\s]*$/i.test(s) ? { value: s } : { problem: 'link' };
    default:
      return s.length > LIMITS.text ? { problem: 'too_long' } : { value: s };
  }
}

/** The change that saves one value: set it, or remove the key when empty. */
export function changeFor(key: string, value: string | number | boolean | null): ValuesChange {
  return value === null ? { set: {}, unset: [key] } : { set: { [key]: value }, unset: [] };
}

/** The definitions in the order the company sees them: by name. */
export function sorted(defs: readonly AttributeDefinition[]): AttributeDefinition[] {
  return [...defs].sort((a, b) => a.name.localeCompare(b.name));
}
