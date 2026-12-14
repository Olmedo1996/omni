import { describe, expect, it } from 'vitest';

import {
  addTag,
  filterParams,
  lastContactSeq,
  type Message,
  mergeMessages,
  normalizeTag,
  parseTeamScope,
  teamParams,
  teamScopeParam,
} from './conversation';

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

describe('tags', () => {
  it('normalises, avoids repeats and respects the limit', () => {
    expect(normalizeTag('  Facturación ')).toBe('facturación');
    expect(normalizeTag('x'.repeat(50))).toHaveLength(32);
    expect(addTag(['vip'], ' VIP ')).toEqual(['vip']);
    expect(addTag(['vip'], '   ')).toEqual(['vip']);
    expect(addTag(['vip'], 'Nuevo')).toEqual(['vip', 'nuevo']);
    const full = Array.from({ length: 10 }, (_, i) => `t${i}`);
    expect(addTag(full, 'otra')).toEqual(full);
  });
});

describe('team scope (spec 0019)', () => {
  const id = '0193A6A4-0000-7000-8000-0000000000B1';

  it('reads mine, none or a team id from the address, and nothing else', () => {
    expect(parseTeamScope('mine')).toBe('mine');
    expect(parseTeamScope('none')).toBe('none');
    expect(parseTeamScope(id)).toEqual({ teamId: id.toLowerCase() });
    expect(parseTeamScope(undefined)).toBeNull();
    expect(parseTeamScope('../x')).toBeNull();
    expect(parseTeamScope('')).toBeNull();
  });

  it('asks the backend for team or team_id, and writes the address back', () => {
    expect(teamParams(null)).toEqual({});
    expect(teamParams('mine')).toEqual({ team: 'mine' });
    expect(teamParams({ teamId: 'abc' })).toEqual({ team_id: 'abc' });
    expect(teamScopeParam(parseTeamScope('none'))).toBe('none');
    expect(teamScopeParam(null)).toBeUndefined();
  });
});
