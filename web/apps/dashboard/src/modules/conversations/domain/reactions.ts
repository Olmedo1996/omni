// Reactions to messages (spec 0045).
import type { Message, ReplyWindow } from './conversation';

export type ReactionActor = 'contact' | 'business' | 'user';
export type ReactionDelivery = 'pending' | 'sent' | 'failed';

export interface Reaction {
  emoji: string;
  /** contact: the contact's; business: the company's, sent to the contact; user: one person's of the team. */
  actor: ReactionActor;
  /** Who of the team put it (business, user). */
  userId: string | null;
  reactedAt: Date;
  /** The state of sending the company's reaction; null for the others. */
  delivery: ReactionDelivery | null;
  failureCode: string | null;
}

/** The reactions the panel offers; Telegram takes all of them (spec 0045 §15). */
export const QUICK_REACTIONS = ['👍', '❤️', '🔥', '🎉', '😢', '🙏'] as const;

/** Why a message of the contact cannot take the company's reaction now. */
export type ReactionBlock = 'window_closed' | 'too_old';

/** What a reaction of the person to a message is: the company's (sent), the person's own (team only), or none. */
export type ReactionMode = { kind: 'business' } | { kind: 'own' } | { kind: 'blocked'; reason: ReactionBlock } | null;

export interface ReactionChannel {
  reactions: boolean;
  maxAgeDays: number | null;
}

const DAY = 24 * 60 * 60 * 1000;

export function reactionMode(
  m: Pick<Message, 'kind' | 'direction' | 'createdAt'>,
  channel: ReactionChannel,
  window: ReplyWindow['state'],
  now: Date,
): ReactionMode {
  if (m.kind === 'note' || !channel.reactions) return { kind: 'own' };
  if (m.direction !== 'incoming') return null;
  if (window === 'closed') return { kind: 'blocked', reason: 'window_closed' };
  if (channel.maxAgeDays !== null && now.getTime() - m.createdAt.getTime() > channel.maxAgeDays * DAY) {
    return { kind: 'blocked', reason: 'too_old' };
  }
  return { kind: 'business' };
}

/** The emoji the person's choice replaces: the company's on a business message, theirs otherwise. */
export function currentReaction(
  reactions: readonly Reaction[],
  mode: ReactionMode,
  me: string | null,
): Reaction | null {
  if (!mode || mode.kind === 'blocked') return null;
  if (mode.kind === 'business') return reactions.find((r) => r.actor === 'business') ?? null;
  return reactions.find((r) => r.actor === 'user' && r.userId === me) ?? null;
}

/** What a choice sends: the same emoji again removes it. */
export function nextReaction(current: Reaction | null, emoji: string): string {
  return current?.emoji === emoji ? '' : emoji;
}

export interface ReactionGroup {
  emoji: string;
  reactions: Reaction[];
}

/** The reactions shown under a message, one chip per emoji, in the order they first came. */
export function groupReactions(reactions: readonly Reaction[]): ReactionGroup[] {
  const out: ReactionGroup[] = [];
  for (const r of reactions) {
    const g = out.find((x) => x.emoji === r.emoji);
    if (g) g.reactions.push(r);
    else out.push({ emoji: r.emoji, reactions: [r] });
  }
  return out;
}
