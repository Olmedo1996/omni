import { describe, expect, it } from 'vitest';
import { currentReaction, groupReactions, nextReaction, type Reaction, reactionMode } from './reactions';

const now = new Date('2026-12-24T12:00:00Z');
const msg = (
  over: Partial<{ kind: 'message' | 'note'; direction: 'incoming' | 'outgoing'; createdAt: Date }> = {},
) => ({
  kind: 'message' as const,
  direction: 'incoming' as const,
  createdAt: new Date('2026-12-24T11:00:00Z'),
  ...over,
});
const wa = { reactions: true, maxAgeDays: 30 };
const r = (over: Partial<Reaction>): Reaction => ({
  emoji: '👍',
  actor: 'contact',
  userId: null,
  reactedAt: now,
  delivery: null,
  failureCode: null,
  ...over,
});

describe('reactionMode', () => {
  it('is the company reaction on a message of the contact in a channel with reactions', () => {
    expect(reactionMode(msg(), wa, 'open', now)).toEqual({ kind: 'business' });
  });
  it('is the team reaction on a note or a channel without reactions', () => {
    expect(reactionMode(msg({ kind: 'note', direction: 'outgoing' }), wa, 'open', now)).toEqual({ kind: 'own' });
    expect(reactionMode(msg(), { reactions: false, maxAgeDays: null }, 'none', now)).toEqual({ kind: 'own' });
  });
  it('offers nothing on the company messages and blocks a closed window or an old message', () => {
    expect(reactionMode(msg({ direction: 'outgoing' }), wa, 'open', now)).toBeNull();
    expect(reactionMode(msg(), wa, 'closed', now)).toEqual({ kind: 'blocked', reason: 'window_closed' });
    expect(reactionMode(msg({ createdAt: new Date('2026-11-01T00:00:00Z') }), wa, 'open', now)).toEqual({
      kind: 'blocked',
      reason: 'too_old',
    });
  });
});

describe('currentReaction and nextReaction', () => {
  const list = [
    r({}),
    r({ actor: 'business', userId: 'u2', emoji: '❤️' }),
    r({ actor: 'user', userId: 'me', emoji: '🔥' }),
  ];
  it('finds the reaction the choice replaces', () => {
    expect(currentReaction(list, { kind: 'business' }, 'me')?.emoji).toBe('❤️');
    expect(currentReaction(list, { kind: 'own' }, 'me')?.emoji).toBe('🔥');
    expect(currentReaction(list, null, 'me')).toBeNull();
  });
  it('removes with the same emoji', () => {
    expect(nextReaction(list[1] ?? null, '❤️')).toBe('');
    expect(nextReaction(list[1] ?? null, '👍')).toBe('👍');
    expect(nextReaction(null, '👍')).toBe('👍');
  });
});

describe('groupReactions', () => {
  it('makes one chip per emoji in arrival order', () => {
    const g = groupReactions([
      r({}),
      r({ actor: 'user', userId: 'a', emoji: '🔥' }),
      r({ actor: 'user', userId: 'b' }),
    ]);
    expect(g.map((x) => [x.emoji, x.reactions.length])).toEqual([
      ['👍', 2],
      ['🔥', 1],
    ]);
  });
});
