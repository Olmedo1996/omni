import { describe, expect, it } from 'vitest';

import { backoff, staleKeys } from './realtime';

const C = '0193a6a4-0000-7000-8000-000000000001';

describe('staleKeys', () => {
  it('refetches the thread only for message events', () => {
    const msg = staleKeys(JSON.stringify({ v: 1, type: 'message.created', conversation_id: C, seq: 3 }));
    expect(msg).toContainEqual(['conversations', 'messages', C]);
    const conv = staleKeys(JSON.stringify({ v: 1, type: 'conversation.updated', conversation_id: C }));
    expect(conv).not.toContainEqual(['conversations', 'messages', C]);
    expect(conv).toContainEqual(['conversations', 'list']);
    // Spec 0083: and its scheduled messages.
    expect(conv).toContainEqual(['conversations', 'scheduled', C]);
  });

  it('typing refetches nothing (spec 0028)', () => {
    const f = JSON.stringify({ v: 1, type: 'conversation.typing', conversation_id: C, actor: 'visitor', typing: true });
    expect(staleKeys(f)).toEqual([]);
  });

  it('a change of deals refetches the board and the sections (spec 0060)', () => {
    expect(staleKeys(JSON.stringify({ v: 1, type: 'deals.changed' }))).toEqual([['deals']]);
  });

  it('resync invalidates everything', () => {
    expect(staleKeys(JSON.stringify({ v: 1, type: 'resync' }))).toEqual([
      ['conversations'],
      ['notifications'],
      ['reminders'],
      ['attributes'],
      ['views'],
      ['deals'],
      ['catalog'],
      ['calls'],
    ]);
  });

  it('a call that rings, is answered or ends refetches the call window (spec 0069)', () => {
    expect(staleKeys(JSON.stringify({ v: 1, type: 'calls.changed' }))).toEqual([['calls']]);
  });

  it('a conversation change refetches its orders (spec 0067)', () => {
    expect(staleKeys(JSON.stringify({ v: 1, type: 'conversation.updated', conversation_id: C }))).toContainEqual([
      'catalog',
      'orders',
    ]);
  });

  it("a change of the company's attributes or views refetches only those (spec 0038)", () => {
    expect(staleKeys(JSON.stringify({ v: 1, type: 'attributes.changed' }))).toEqual([['attributes']]);
    expect(staleKeys(JSON.stringify({ v: 1, type: 'views.changed' }))).toEqual([['views']]);
  });

  it('a notice change refetches only the notices (spec 0030)', () => {
    expect(staleKeys(JSON.stringify({ v: 1, type: 'notification.changed' }))).toEqual([
      ['notifications'],
      ['reminders'],
    ]);
  });

  it('ignores unknown versions, bad JSON and events without a conversation', () => {
    expect(staleKeys(JSON.stringify({ v: 2, type: 'message.created', conversation_id: C }))).toEqual([]);
    expect(staleKeys('not json')).toEqual([]);
    expect(staleKeys(JSON.stringify({ v: 1, type: 'message.created' }))).toEqual([]);
  });
});

describe('backoff', () => {
  it('grows and is capped', () => {
    expect([0, 1, 2, 10].map(backoff)).toEqual([1000, 2000, 4000, 30_000]);
  });
});
