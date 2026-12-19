import { describe, expect, it } from 'vitest';

import { arrivals, badge, type Notice, sounds, titleWithCount } from './notification';

const notice = (id: string, count = 1, reason: Notice['reason'] = 'new_message'): Notice => ({
  id,
  conversationId: `c-${id}`,
  conversationNumber: 1,
  inboxId: 'i',
  contactId: 'p',
  reason,
  count,
  read: false,
  actor: { type: 'contact', id: null },
  lastActivityAt: new Date(0),
});

describe('notifications domain', () => {
  it('caps the badge at 99+', () => {
    expect(badge(3)).toBe('3');
    expect(badge(100)).toBe('99+');
  });

  it('keeps one count in front of the title', () => {
    expect(titleWithCount('Bandeja · omni', 3)).toBe('(3) Bandeja · omni');
    expect(titleWithCount('(3) Bandeja · omni', 5)).toBe('(5) Bandeja · omni');
    expect(titleWithCount('(99+) Bandeja · omni', 0)).toBe('Bandeja · omni');
  });

  it('plays for my conversations or for everything', () => {
    expect(sounds('off', 'assigned')).toBe(false);
    expect(sounds('mine', 'mention')).toBe(true);
    expect(sounds('mine', 'new_conversation')).toBe(false);
    expect(sounds('all', 'new_conversation')).toBe(true);
  });

  it('finds the notices that are new or grew since the last look', () => {
    const first = arrivals(new Map(), [notice('a'), notice('b', 2)]);
    expect(first.fresh.map((n) => n.id)).toEqual(['a', 'b']);
    const second = arrivals(first.next, [notice('a'), notice('b', 3), notice('c')]);
    expect(second.fresh.map((n) => n.id)).toEqual(['b', 'c']);
    expect(arrivals(second.next, [notice('a')]).fresh).toEqual([]);
  });
});
