// Search of conversations, messages and contacts (spec 0032). Pure: types, the rules of the
// box (when a text is worth sending), the recent searches and the highlight of a snippet.

export const KINDS = ['all', 'conversations', 'messages', 'contacts'] as const;
export type Kind = (typeof KINDS)[number];

export const STATUSES = ['open', 'pending', 'snoozed', 'resolved'] as const;
export type Status = (typeof STATUSES)[number];

export const SENDERS = ['contact', 'agent', 'automation', 'note'] as const;
export type Sender = (typeof SENDERS)[number];

export const RANGES = ['7d', '30d', '90d', 'any'] as const;
export type DateRange = (typeof RANGES)[number];

/** Limits of §5 and §9. */
export const LIMITS = { minChars: 2, maxChars: 200, debounceMs: 300, recent: 5, preview: 5, page: 20 } as const;

export interface Range {
  start: number;
  end: number;
}

export interface Snippet {
  text: string;
  cutStart: boolean;
  cutEnd: boolean;
  ranges: Range[];
}

export interface MessageHit {
  id: string;
  conversationId: string;
  conversationNumber: number;
  seq: number;
  inboxId: string;
  conversationStatus: Status;
  contactId: string;
  contactName: string;
  kind: 'message' | 'note';
  senderType: 'contact' | 'user' | 'automation';
  senderId: string | null;
  senderLabel: string;
  createdAt: string;
  snippet: Snippet;
  attachmentName: string;
}

export interface ConversationHit {
  id: string;
  number: number;
  inboxId: string;
  status: Status;
  contactId: string;
  contactName: string;
  assigneeId: string | null;
  lastActivityAt: string;
}

export interface ContactHit {
  id: string;
  name: string;
  email: string;
  phone: string;
  blocked: boolean;
  conversations: number;
}

export interface Page<T> {
  items: T[];
  nextCursor: string | null;
}

/** Why a section of the overview did not come; the others still did. */
export type SectionError = 'timeout' | 'forbidden' | 'unavailable';

export interface Section<T> extends Page<T> {
  error: SectionError | null;
}

export interface Overview {
  conversations: Section<ConversationHit>;
  messages: Section<MessageHit>;
  contacts: Section<ContactHit>;
}

export interface Filters {
  range: DateRange;
  inboxIds: string[];
  from: Sender | null;
  statuses: Status[];
}

export const NO_FILTERS: Filters = { range: 'any', inboxIds: [], from: null, statuses: [] };

export function hasFilters(f: Filters): boolean {
  return f.range !== 'any' || f.inboxIds.length > 0 || f.from !== null || f.statuses.length > 0;
}

/** The moment a date range starts, or null for any time. */
export function since(range: DateRange, now: Date): Date | null {
  const days = { '7d': 7, '30d': 30, '90d': 90, any: 0 }[range];
  if (!days) return null;
  return new Date(now.getTime() - days * 24 * 60 * 60 * 1000);
}

/**
 * The text to send for what is typed, or '' when it is not worth a search yet: fewer than 2
 * characters, unless it is a conversation number (§5.1).
 */
export function searchable(typed: string): string {
  const t = typed.trim().slice(0, LIMITS.maxChars);
  if (/^#?\d+$/.test(t)) return t;
  return [...t].length >= LIMITS.minChars ? t : '';
}

/** Adds a search to the front of the recent ones: no repeats, at most LIMITS.recent. */
export function addRecent(list: readonly string[], q: string): string[] {
  const t = q.trim();
  if ([...t].length < LIMITS.minChars) return [...list];
  return [t, ...list.filter((x) => x.toLowerCase() !== t.toLowerCase())].slice(0, LIMITS.recent);
}

export interface Part {
  text: string;
  mark: boolean;
}

/** Splits a snippet into plain and marked parts, for a highlight without HTML. */
export function highlight(s: Snippet): Part[] {
  const parts: Part[] = [];
  let at = 0;
  const ranges = [...s.ranges]
    .filter((r) => r.start >= 0 && r.end <= s.text.length && r.start < r.end)
    .sort((a, b) => a.start - b.start);
  for (const r of ranges) {
    if (r.start < at) continue;
    if (r.start > at) parts.push({ text: s.text.slice(at, r.start), mark: false });
    parts.push({ text: s.text.slice(r.start, r.end), mark: true });
    at = r.end;
  }
  if (at < s.text.length) parts.push({ text: s.text.slice(at), mark: false });
  return parts;
}
