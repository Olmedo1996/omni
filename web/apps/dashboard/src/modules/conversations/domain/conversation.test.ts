import { describe, expect, it } from 'vitest';

import { filterParams, lastContactSeq, type Message, mergeMessages } from './conversation';

const msg = (id: string, seq: number, over: Partial<Message> = {}): Message => ({
  id,
  conversationId: 'c',
  seq,
  direction: 'incoming',
  kind: 'message',
  body: id,
  senderType: 'contact',
  senderId: null,
  deliveryStatus: 'none',
  failureCode: null,
  createdAt: new Date(0),
  ...over,
});

describe('mergeMessages', () => {
  it('orders by seq and keeps one copy per id, the newer one', () => {
    const a = msg('a', 1);
    const b = msg('b', 2, { deliveryStatus: 'pending' });
    const merged = mergeMessages([b, a], [msg('b', 2, { deliveryStatus: 'sent' }), msg('c', 3)]);
    expect(merged.map((m) => m.id)).toEqual(['a', 'b', 'c']);
    expect(merged[1]?.deliveryStatus).toBe('sent');
  });
});

describe('lastContactSeq', () => {
  it('ignores what the agent wrote', () => {
    expect(lastContactSeq([msg('a', 1), msg('b', 2, { senderType: 'user' }), msg('c', 3)])).toBe(3);
    expect(lastContactSeq([msg('b', 2, { senderType: 'user' })])).toBe(0);
  });
});

describe('filterParams', () => {
  it('maps each filter to the query of the list', () => {
    expect(filterParams('mine')).toEqual({ status: 'open', assignee: 'me' });
    expect(filterParams('unassigned')).toEqual({ status: 'open', assignee: 'unassigned' });
    expect(filterParams('resolved')).toEqual({ status: 'resolved' });
  });
});
