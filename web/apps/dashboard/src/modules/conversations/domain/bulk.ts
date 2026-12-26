// Bulk actions and the next conversation (spec 0026). Pure: the pages keep the state and call these.
import type { Priority } from './conversation';

/** The most conversations one operation takes; also the most the bar lets anyone select. */
export const MAX_BULK = 100;

export type BulkAction =
  | { type: 'resolve' }
  | { type: 'reopen' }
  | { type: 'assign'; userId: string | null }
  | { type: 'set_team'; teamId: string | null }
  | { type: 'add_tags'; tags: string[] }
  | { type: 'remove_tags'; tags: string[] }
  | { type: 'set_priority'; priority: Priority }
  | { type: 'apply_macro'; macroId: string; macroVersion: number };

export type BulkActionType = BulkAction['type'];

export type BulkOutcome = 'changed' | 'unchanged' | 'failed' | 'not_processed';

export const BULK_REASONS = [
  'not_found',
  'forbidden',
  'not_owner',
  'invalid_transition',
  'active_conversation_exists',
  'not_inbox_member',
  'team_not_found',
  'tags_limit',
  'macro_not_applicable',
  'conversation_changed',
  'required_attributes_missing',
] as const;
export type BulkReason = (typeof BULK_REASONS)[number];

export interface BulkItem {
  /** The conversation at the same position of the request: the answer never repeats ids. */
  conversationId: string;
  outcome: BulkOutcome;
  reason: BulkReason | null;
  /** For macro_not_applicable: the macro's own reason, like variable_missing. */
  detail: string | null;
}

export interface BulkSummary {
  changed: number;
  unchanged: number;
  failed: number;
  notProcessed: number;
}

export interface BulkResult {
  duplicate: boolean;
  summary: BulkSummary;
  items: BulkItem[];
}

export interface BulkRequest {
  /** Made once per confirmation; a retry with the same key repeats nothing. */
  key: string;
  conversationIds: string[];
  action: BulkAction;
}

const MAX_TAGS = 10;
const MAX_TAG = 32;

/** "a, b , a" → ["a", "b"]; null when it is not 1 to 10 tags of up to 32 characters. */
export function parseTags(text: string): string[] | null {
  const tags = [
    ...new Set(
      text
        .split(',')
        .map((x) => x.trim())
        .filter(Boolean),
    ),
  ];
  return tags.length >= 1 && tags.length <= MAX_TAGS && tags.every((x) => x.length <= MAX_TAG) ? tags : null;
}

/** The selection: ids in the order they were marked, and the last one clicked for Shift ranges. */
export interface Selection {
  ids: readonly string[];
  anchor: string | null;
}

export const EMPTY_SELECTION: Selection = { ids: [], anchor: null };

/** Marks or unmarks one conversation. Never past MAX_BULK. */
export function toggle(s: Selection, id: string): Selection {
  if (s.ids.includes(id)) return { ids: s.ids.filter((x) => x !== id), anchor: id };
  if (s.ids.length >= MAX_BULK) return s;
  return { ids: [...s.ids, id], anchor: id };
}

/**
 * Shift+click: marks everything between the anchor and `id` in the order of the list, keeping
 * what was already marked. Without an anchor in the list it marks only `id`.
 */
export function selectRange(s: Selection, list: readonly string[], id: string): Selection {
  const from = s.anchor === null ? -1 : list.indexOf(s.anchor);
  const to = list.indexOf(id);
  if (from === -1 || to === -1) return s.ids.includes(id) ? { ...s, anchor: id } : toggle(s, id);
  const [lo, hi] = from < to ? [from, to] : [to, from];
  const ids = [...s.ids];
  for (const x of list.slice(lo, hi + 1)) {
    if (ids.length >= MAX_BULK) break;
    if (!ids.includes(x)) ids.push(x);
  }
  return { ids, anchor: id };
}

/** "Select the loaded ones": what the list shows, in its order, up to MAX_BULK. */
export function selectLoaded(list: readonly string[]): Selection {
  const ids = list.slice(0, MAX_BULK);
  return { ids, anchor: ids.at(-1) ?? null };
}

/** Keeps only what the list still shows, so a filter change never acts on hidden rows. */
export function keepVisible(s: Selection, list: readonly string[]): Selection {
  const shown = new Set(list);
  const ids = s.ids.filter((x) => shown.has(x));
  if (ids.length === s.ids.length) return s;
  return { ids, anchor: s.anchor !== null && shown.has(s.anchor) ? s.anchor : null };
}

/** After a result: what failed or was not reached stays marked, for a retry or a fix (§15, 6). */
export function afterResult(items: readonly BulkItem[]): Selection {
  const ids = items.filter((i) => i.outcome === 'failed' || i.outcome === 'not_processed').map((i) => i.conversationId);
  return { ids, anchor: ids.at(-1) ?? null };
}

/** The numbers of a result, counted from its items. */
export function summarize(items: readonly BulkItem[]): BulkSummary {
  const count = (o: BulkOutcome) => items.filter((i) => i.outcome === o).length;
  return {
    changed: count('changed'),
    unchanged: count('unchanged'),
    failed: count('failed'),
    notProcessed: count('not_processed'),
  };
}

/** Whether the action moves a conversation out of a list filtered by status. */
export function leavesList(action: BulkActionType, filter: string): boolean {
  if (action === 'resolve') return filter !== 'resolved';
  if (action === 'reopen') return filter === 'resolved';
  return false;
}

/**
 * The conversation to open once `current` leaves the list (spec 0026 §4): the next one that stays,
 * else the one before; null when nothing is left. `gone` are the ids that left with it.
 */
export function nextOpen(
  list: readonly string[],
  current: string,
  gone: ReadonlySet<string> = new Set(),
): string | null {
  const i = list.indexOf(current);
  const stays = (x: string) => x !== current && !gone.has(x);
  if (i === -1) return list.find(stays) ?? null;
  return list.slice(i + 1).find(stays) ?? [...list.slice(0, i)].reverse().find(stays) ?? null;
}
