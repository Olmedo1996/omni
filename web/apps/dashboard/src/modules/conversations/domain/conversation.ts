// What the inbox screens work with (spec 0015). Plain data: no framework, no HTTP.

export type ConversationStatus = 'open' | 'pending' | 'snoozed' | 'resolved';
export type DeliveryStatus = 'none' | 'pending' | 'sent' | 'delivered' | 'read' | 'failed' | 'unknown';
export type MessageKind = 'message' | 'note';
export type SenderType = 'contact' | 'user' | 'system';
export type Priority = 'none' | 'low' | 'medium' | 'high' | 'urgent';

export const PRIORITIES: readonly Priority[] = ['none', 'low', 'medium', 'high', 'urgent'];
/** Limits of a tag (spec 0018); the backend enforces them, the editor avoids the round trip. */
export const MAX_TAGS = 10;
export const MAX_TAG_LENGTH = 32;

export interface Conversation {
  id: string;
  number: number;
  inboxId: string;
  contactId: string;
  status: ConversationStatus;
  assigneeId: string | null;
  lastSeq: number;
  unread: boolean;
  version: number;
  lastActivityAt: Date;
  createdAt: Date | null;
  priority: Priority;
  tags: string[];
  /** The start of the last message (never a note); empty when there is none. */
  lastMessagePreview: string;
  lastMessageDirection: 'incoming' | 'outgoing' | null;
  firstReplyAt: Date | null;
  /** The team it was handed to (spec 0019); null when it has none. */
  teamId: string | null;
}

/** A tag as the backend stores it: trimmed and lowercase. Empty means "nothing to add". */
export function normalizeTag(raw: string): string {
  return raw.trim().toLowerCase().slice(0, MAX_TAG_LENGTH);
}

/** The tags after adding one: no repeats, no more than MAX_TAGS (the same list if it does not fit). */
export function addTag(tags: readonly string[], raw: string): string[] {
  const tag = normalizeTag(raw);
  if (!tag || tags.includes(tag) || tags.length >= MAX_TAGS) return [...tags];
  return [...tags, tag];
}

export interface Message {
  id: string;
  conversationId: string;
  seq: number;
  direction: 'incoming' | 'outgoing';
  kind: MessageKind;
  body: string;
  senderType: SenderType;
  senderId: string | null;
  deliveryStatus: DeliveryStatus;
  failureCode: string | null;
  createdAt: Date;
}

export type ConversationFilter = 'mine' | 'unassigned' | 'open' | 'resolved';

/** The numbers shown on the tabs; the keys are the filters. */
export type ConversationCounts = Record<ConversationFilter, number>;

export interface ConversationPage {
  items: Conversation[];
  nextCursor: string | null;
}

export interface MessagePage {
  items: Message[];
  hasMore: boolean;
}

export interface OutgoingMessage {
  kind: MessageKind;
  body: string;
  /** Stable per draft: sending twice returns the same message (spec 0012). */
  clientMessageId: string;
  lastSeenSeq: number;
}

/** The messages in seq order, one per id; the newer copy of an id wins (a status update). */
export function mergeMessages(current: readonly Message[], incoming: readonly Message[]): Message[] {
  const byId = new Map<string, Message>();
  for (const m of current) byId.set(m.id, m);
  for (const m of incoming) byId.set(m.id, m);
  return [...byId.values()].sort((a, b) => a.seq - b.seq);
}

/** Last position of a message the contact wrote: what the composer has "seen". */
export function lastContactSeq(messages: readonly Message[]): number {
  let seq = 0;
  for (const m of messages) if (m.senderType === 'contact' && m.seq > seq) seq = m.seq;
  return seq;
}

/** What the filters of the list ask the backend for. */
export function filterParams(f: ConversationFilter): { status?: 'open' | 'resolved'; assignee?: 'me' | 'unassigned' } {
  switch (f) {
    case 'mine':
      return { status: 'open', assignee: 'me' };
    case 'unassigned':
      return { status: 'open', assignee: 'unassigned' };
    case 'open':
      return { status: 'open' };
    case 'resolved':
      return { status: 'resolved' };
  }
}

/**
 * Which team's conversations the list shows (spec 0019): those of the person's teams, those with
 * no team, or those of one team. null shows every conversation.
 */
export type TeamScope = 'mine' | 'none' | { teamId: string };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** The scope written in the address (`?team=mine|none|<id>`); anything else is no scope. */
export function parseTeamScope(raw: string | undefined): TeamScope | null {
  if (raw === 'mine' || raw === 'none') return raw;
  return raw && UUID.test(raw) ? { teamId: raw.toLowerCase() } : null;
}

/** The value of `?team=` for a scope; the inverse of parseTeamScope. */
export function teamScopeParam(scope: TeamScope | null): string | undefined {
  if (scope === null) return undefined;
  return typeof scope === 'string' ? scope : scope.teamId;
}

/** What a team scope asks the backend for. */
export function teamParams(scope: TeamScope | null): { team?: 'mine' | 'none'; team_id?: string } {
  if (scope === null) return {};
  return typeof scope === 'string' ? { team: scope } : { team_id: scope.teamId };
}

export interface TagUse {
  tag: string;
  uses: number;
}
