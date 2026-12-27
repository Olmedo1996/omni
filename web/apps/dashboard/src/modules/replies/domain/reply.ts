// What the canned replies and macros screens work with (spec 0024). Plain data and pure rules:
// no framework, no HTTP.

export type Scope = 'shared' | 'personal';
export type ScopeFilter = 'all' | 'shared' | 'mine';

/** Limits the backend enforces (spec 0024 §5); the forms check them first to save the round trip. */
export const MAX_SHORTCUT = 32;
export const MAX_TITLE = 80;
export const MAX_BODY = 4096;
export const MAX_MACRO_NAME = 80;
export const MAX_ACTIONS = 10;
export const MAX_ACTION_TAGS = 10;
export const SHORTCUT_PATTERN = /^[a-z0-9_-]{1,32}$/;

/** The choices a reply offers the contact (spec 0062); the composer sends them with the text. */
export interface ReplyOptions {
  items: Array<{ title: string; description: string }>;
  listButton?: string;
}

export interface CannedReply {
  id: string;
  scope: Scope;
  shortcut: string;
  title: string;
  body: string;
  options: ReplyOptions | null;
  version: number;
  updatedAt: Date;
}

export interface ReplyFields {
  scope: Scope;
  shortcut: string;
  title: string;
  body: string;
  /** Null for a reply of text alone. */
  options: ReplyOptions | null;
}

export type ActionType =
  | 'send_message'
  | 'add_note'
  | 'add_tags'
  | 'remove_tags'
  | 'set_priority'
  | 'set_team'
  | 'assign'
  | 'resolve';

export const ACTION_TYPES: readonly ActionType[] = [
  'send_message',
  'add_note',
  'add_tags',
  'remove_tags',
  'set_priority',
  'set_team',
  'assign',
  'resolve',
];

export type Priority = 'none' | 'low' | 'medium' | 'high' | 'urgent';
export const PRIORITIES: readonly Priority[] = ['none', 'low', 'medium', 'high', 'urgent'];
export type AssignTo = 'me' | 'user' | 'nobody';

/** One step of a macro. Only the fields of its type are set. */
export interface MacroAction {
  type: ActionType;
  body?: string;
  tags?: string[];
  priority?: Priority;
  /** For set_team: the team, or null for none. */
  teamId?: string | null;
  to?: AssignTo;
  userId?: string | null;
}

export interface Macro {
  id: string;
  scope: Scope;
  name: string;
  actions: MacroAction[];
  version: number;
  updatedAt: Date;
}

export interface MacroFields {
  scope: Scope;
  name: string;
  actions: MacroAction[];
}

export type ProblemReason =
  | 'variable_missing'
  | 'forbidden'
  | 'not_assignable'
  | 'unknown_team'
  | 'conversation_resolved'
  | 'reply_window_closed'
  | 'contact_blocked'
  | 'not_assignee'
  | 'too_many_tags'
  | 'required_attributes_missing'
  | 'invalid';

export interface PreviewAction {
  index: number;
  action: MacroAction;
  missing: string[];
  problem: ProblemReason | null;
}

export interface MacroPreview {
  macroId: string;
  macroVersion: number;
  applicable: boolean;
  actions: PreviewAction[];
}

export interface ActionResult {
  index: number;
  action: ActionType;
  outcome: 'applied' | 'unchanged';
}

export interface MacroApplication {
  duplicate: boolean;
  results: ActionResult[];
}

/** A macro has a starting body when it sends or notes; that body is the one a preview shows first. */
export function actionHasText(t: ActionType): boolean {
  return t === 'send_message' || t === 'add_note';
}

export * from './variables';

/**
 * The replies that match what was typed after `/`, in the order of spec 0024 §4: a shortcut that
 * starts with it, then one that contains it, then the title or the text. The personal one first
 * when two share a shortcut.
 */
export function rankReplies(replies: readonly CannedReply[], query: string): CannedReply[] {
  const q = query.trim().toLowerCase();
  const rank = (r: CannedReply): number => {
    if (q === '' || r.shortcut.startsWith(q)) return 0;
    if (r.shortcut.includes(q)) return 1;
    if (r.title.toLowerCase().includes(q) || r.body.toLowerCase().includes(q)) return 2;
    return -1;
  };
  return replies
    .map((r) => ({ r, k: rank(r) }))
    .filter((x) => x.k >= 0)
    .sort(
      (a, b) =>
        a.k - b.k ||
        a.r.shortcut.localeCompare(b.r.shortcut) ||
        (a.r.scope === b.r.scope ? 0 : a.r.scope === 'personal' ? -1 : 1),
    )
    .map((x) => x.r);
}

/** What a `/` at the start of a line before the caret asks for; null when the menu is not open. */
export function slashQuery(text: string, caret: number): { start: number; query: string } | null {
  const start = text.lastIndexOf('\n', caret - 1) + 1;
  const m = /^\/([a-z0-9_-]*)$/i.exec(text.slice(start, caret));
  return m ? { start, query: (m[1] ?? '').toLowerCase() } : null;
}

/** Personal ones first, then by shortcut or name: the order of the lists. */
export function byScopeThen<T extends { scope: Scope }>(key: (v: T) => string) {
  return (a: T, b: T) => (a.scope === b.scope ? 0 : a.scope === 'personal' ? -1 : 1) || key(a).localeCompare(key(b));
}

/** Whether applying the macro resolved the conversation (spec 0026 §4: the inbox opens the next). */
export function resolvedBy(application: MacroApplication): boolean {
  return application.results.some((r) => r.action === 'resolve' && r.outcome === 'applied');
}
