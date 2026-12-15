// The variables of spec 0024 §5.3, apart from the rest of the domain: the inbox fills them,
// so this file loads with the router while the rest of the module loads with its pages.

/** The only names a text may use between {{ and }} (spec 0024 §5.3). */
export const VARIABLES = [
  'contact.name',
  'contact.first_name',
  'contact.last_name',
  'contact.email',
  'contact.phone',
  'agent.name',
  'agent.first_name',
  'inbox.name',
  'conversation.number',
] as const;
export type Variable = (typeof VARIABLES)[number];

const KNOWN = new Set<string>(VARIABLES);
const PLACEHOLDER = /\{\{\s*([^{}]*?)\s*\}\}/g;

/** The values of the variables for one conversation. A blank value is absent. */
export type Values = Partial<Record<Variable, string>>;

export interface ValueSource {
  contactName?: string | null;
  contactEmail?: string | null;
  contactPhone?: string | null;
  agentName?: string | null;
  inboxName?: string | null;
  number?: number | null;
}

function splitName(name: string): [string, string] {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  return [parts[0] ?? '', parts.slice(1).join(' ')];
}

/** Builds the values the way the server does: the first name is the first word of the name. */
export function buildValues(s: ValueSource): Values {
  const v: Values = {};
  const set = (k: Variable, value: string | null | undefined) => {
    const t = value?.trim() ?? '';
    if (t !== '') v[k] = t;
  };
  const name = s.contactName ?? '';
  const [first, last] = splitName(name);
  set('contact.name', name);
  set('contact.first_name', first);
  set('contact.last_name', last);
  set('contact.email', s.contactEmail);
  set('contact.phone', s.contactPhone);
  set('agent.name', s.agentName);
  set('agent.first_name', splitName(s.agentName ?? '')[0]);
  set('inbox.name', s.inboxName);
  set('conversation.number', s.number ? String(s.number) : '');
  return v;
}

/** Replaces every known variable in one pass; a value is never read as another variable. */
export function render(text: string, values: Values): { text: string; missing: string[] } {
  const missing: string[] = [];
  const out = text.replace(PLACEHOLDER, (whole, name: string) => {
    if (!KNOWN.has(name)) return whole;
    const value = values[name as Variable];
    if (value !== undefined) return value;
    if (!missing.includes(name)) missing.push(name);
    return whole;
  });
  return { text: out, missing };
}

/** The known variables still written in a text: what is left without a value after inserting. */
export function unresolvedVariables(text: string): string[] {
  const out: string[] = [];
  for (const m of text.matchAll(PLACEHOLDER)) {
    const name = m[1] ?? '';
    if (KNOWN.has(name) && !out.includes(name)) out.push(name);
  }
  return out;
}

/** The first name between {{ }} that is not a known variable, or null. */
export function unknownVariable(text: string): string | null {
  for (const m of text.matchAll(PLACEHOLDER)) {
    const name = m[1] ?? '';
    if (!KNOWN.has(name)) return name;
  }
  return null;
}
