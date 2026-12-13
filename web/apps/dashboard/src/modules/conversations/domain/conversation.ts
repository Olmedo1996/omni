// What the inbox screens work with (spec 0015). Plain data: no framework, no HTTP.

export type ConversationStatus = 'open' | 'pending' | 'snoozed' | 'resolved';
export type DeliveryStatus = 'none' | 'pending' | 'sent' | 'delivered' | 'read' | 'failed' | 'unknown';
export type MessageKind = 'message' | 'note';
export type SenderType = 'contact' | 'user' | 'system';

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
