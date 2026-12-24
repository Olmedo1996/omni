import { describe, expect, it } from 'vitest';

import type { Message } from './conversation';
import { type Activity, buildTimeline, dayName, GROUP_WINDOW_MS } from './timeline';

const MIN = 60_000;
const DAY = 24 * 60 * MIN;
const base = Date.UTC(2026, 11, 20, 10, 0);
const dayOf = (d: Date) => d.toISOString().slice(0, 10);
const m = (id: string, at: number, over: Partial<Message> = {}) =>
  ({ id, createdAt: new Date(base + at), kind: 'message', senderType: 'contact', senderId: 'c1', ...over }) as Message;
const act = (id: string, at: number): Activity => ({
  id,
  kind: 'resolved',
  at: new Date(base + at),
  actorType: 'user',
  actorId: 'u1',
  actorLabel: null,
  targetId: null,
  reason: null,
  rating: null,
  fields: [],
});
const shape = (items: ReturnType<typeof buildTimeline>) =>
  items.map((x) =>
    x.kind === 'day' ? x.key : x.kind === 'activity' ? `a:${x.a.id}` : `${x.m.id}${x.first ? '*' : ''}`,
  );

describe('buildTimeline', () => {
  it('separates the days and groups an author within five minutes', () => {
    const out = buildTimeline(
      [m('a', 0), m('b', 2 * MIN), m('c', 2 * MIN + GROUP_WINDOW_MS + 1), m('d', DAY), m('e', DAY + 2 * DAY)],
      [],
      false,
      dayOf,
    );
    expect(shape(out)).toEqual(['day-2026-12-20', 'a*', 'b', 'c*', 'day-2026-12-21', 'd*', 'day-2026-12-23', 'e*']);
  });

  it('starts a group when the author or the kind changes', () => {
    const out = buildTimeline(
      [
        m('a', 0),
        m('b', MIN, { senderType: 'user', senderId: 'u1', direction: 'outgoing' }),
        m('c', 2 * MIN, { senderType: 'user', senderId: 'u2', direction: 'outgoing' }),
        m('d', 3 * MIN, { senderType: 'user', senderId: 'u2', kind: 'note' }),
      ],
      [],
      false,
      dayOf,
    );
    expect(shape(out)).toEqual(['day-2026-12-20', 'a*', 'b*', 'c*', 'd*']);
  });

  it('puts the activity between the messages and breaks the group around it', () => {
    const out = buildTimeline([m('a', 0), m('b', 2 * MIN)], [act('x', MIN), act('y', 3 * MIN)], false, dayOf);
    expect(shape(out)).toEqual(['day-2026-12-20', 'a*', 'a:x', 'b*', 'a:y']);
  });

  it('keeps an activity older than the loaded page until that page is loaded', () => {
    expect(shape(buildTimeline([m('b', 3 * MIN)], [act('x', MIN)], true, dayOf))).toEqual(['day-2026-12-20', 'b*']);
    expect(shape(buildTimeline([m('b', 3 * MIN)], [act('x', MIN)], false, dayOf))).toEqual([
      'day-2026-12-20',
      'a:x',
      'b*',
    ]);
  });
});

describe('dayName', () => {
  it('names today and yesterday, and dates the rest', () => {
    expect(dayName('2026-12-24', '2026-12-24', '2026-12-23')).toBe('today');
    expect(dayName('2026-12-23', '2026-12-24', '2026-12-23')).toBe('yesterday');
    expect(dayName('2026-12-01', '2026-12-24', '2026-12-23')).toBe('date');
  });
});
