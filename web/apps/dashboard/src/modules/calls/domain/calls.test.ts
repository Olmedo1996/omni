import { describe, expect, it } from 'vitest';

import { type Call, elapsed, formatDuration, isMissed, myCall, myOutgoing, ringingForMe } from './calls';

const base: Call = {
  id: 'c1',
  inboxId: 'i1',
  inboxName: 'WhatsApp',
  conversationId: 'v1',
  conversationNumber: 7,
  contactId: 'k1',
  contactName: 'Beto',
  direction: 'inbound',
  status: 'ringing',
  reason: null,
  acceptedBy: null,
  startedBy: null,
  ringsForMe: true,
  ringingAt: new Date('2026-12-30T10:00:00Z'),
  answeredAt: null,
  endedAt: null,
  durationSeconds: null,
  sdpOffer: 'v=0',
  sdpAnswer: null,
  record: false,
  recording: null,
};

describe('calls domain', () => {
  it('formats durations', () => {
    expect(formatDuration(7)).toBe('0:07');
    expect(formatDuration(750)).toBe('12:30');
    expect(formatDuration(3723)).toBe('1:02:03');
    expect(formatDuration(-3)).toBe('0:00');
  });

  it('lists what rings for me, oldest first, with an offer', () => {
    const later = { ...base, id: 'c2', ringingAt: new Date('2026-12-30T10:00:05Z') };
    const notMine = { ...base, id: 'c3', ringsForMe: false };
    const noOffer = { ...base, id: 'c4', sdpOffer: null };
    expect(ringingForMe([later, base, notMine, noOffer]).map((c) => c.id)).toEqual(['c1', 'c2']);
  });

  it('finds the call I am in', () => {
    const live = { ...base, id: 'c5', status: 'in_progress' as const, acceptedBy: 'u1' };
    expect(myCall([base, live], 'u1')?.id).toBe('c5');
    expect(myCall([live], 'u2')).toBeUndefined();
    expect(myCall([live], undefined)).toBeUndefined();
  });

  it('finds the call I am making while it rings at the customer', () => {
    const out = { ...base, id: 'c6', direction: 'outbound' as const, ringsForMe: false, startedBy: 'u1' };
    expect(myOutgoing([base, out], 'u1')?.id).toBe('c6');
    expect(myOutgoing([out], 'u2')).toBeUndefined();
    expect(myOutgoing([{ ...out, status: 'in_progress' as const }], 'u1')).toBeUndefined();
  });

  it('counts the seconds talked and tells missed calls', () => {
    const answered = { answeredAt: new Date('2026-12-30T10:00:00Z') };
    expect(elapsed(answered, new Date('2026-12-30T10:01:05Z'))).toBe(65);
    expect(elapsed({ answeredAt: null }, new Date())).toBe(0);
    expect(isMissed({ status: 'missed' })).toBe(true);
    expect(isMissed({ status: 'completed' })).toBe(false);
  });
});
