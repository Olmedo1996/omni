// The notices of the signed-in person (spec 0030). Pure types and rules, no I/O.

export const REASONS = [
  'assigned',
  'new_message',
  'new_conversation',
  'mention',
  'sla_missed',
  'reminder',
  'order_paid',
] as const;
export type Reason = (typeof REASONS)[number];

export const isReason = (v: unknown): v is Reason =>
  typeof v === 'string' && (REASONS as readonly string[]).includes(v);

export interface Notice {
  id: string;
  conversationId: string;
  conversationNumber: number;
  inboxId: string;
  contactId: string;
  reason: Reason;
  count: number;
  read: boolean;
  actor: { type: 'user' | 'contact' | 'system'; id: string | null };
  lastActivityAt: Date;
}

export interface NoticePage {
  items: Notice[];
  nextCursor: string | null;
}

export interface Media {
  inApp: boolean;
  email: boolean;
  push: boolean;
}

export const SOUND_MODES = ['off', 'mine', 'all'] as const;
export type SoundMode = (typeof SOUND_MODES)[number];

export const isSoundMode = (v: unknown): v is SoundMode =>
  typeof v === 'string' && (SOUND_MODES as readonly string[]).includes(v);

export interface Preferences {
  types: Record<Reason, Media>;
  sound: { mode: SoundMode; always: boolean };
}

/** What the bell shows: "99+" past 99. */
export function badge(count: number): string {
  return count > 99 ? '99+' : String(count);
}

/** The tab title with the unread count in front: "(3) Miembros · omni". */
export function titleWithCount(title: string, count: number): string {
  const bare = title.replace(/^\(\d+\+?\) /, '');
  return count > 0 ? `(${badge(count)}) ${bare}` : bare;
}

/** Whether a notice of this reason plays the sound with this mode (spec 0030 §9, P6). */
export function sounds(mode: SoundMode, reason: Reason): boolean {
  if (mode === 'off') return false;
  if (mode === 'all') return true;
  return reason !== 'new_conversation'; // "mine": what is about the person's own work
}

/**
 * The unread notices that are new since the last look: a notice not seen before, or one whose
 * count grew. `seen` maps ids to counts; the caller keeps the returned map for the next look.
 */
export function arrivals(
  seen: ReadonlyMap<string, number>,
  unread: readonly Notice[],
): { fresh: Notice[]; next: Map<string, number> } {
  const next = new Map<string, number>();
  const fresh: Notice[] = [];
  for (const n of unread) {
    next.set(n.id, n.count);
    const before = seen.get(n.id);
    if (before === undefined || n.count > before) fresh.push(n);
  }
  return { fresh, next };
}
