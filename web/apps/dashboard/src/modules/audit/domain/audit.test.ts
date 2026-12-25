import { describe, expect, it } from 'vitest';

import { actorsOf, filterQuery, objectOf, valueText } from './audit';

describe('audit domain (spec 0050)', () => {
  it('names the object of an action', () => {
    expect(objectOf('member.role_changed')).toBe('member');
    expect(objectOf('odd')).toBe('odd');
  });

  it('turns days into the start of from and the end of to', () => {
    const q = filterQuery({ action: 'apikey.created', from: '2027-01-01', to: '2027-01-01' });
    expect(q.get('action')).toBe('apikey.created');
    const from = new Date(q.get('from') ?? '');
    const to = new Date(q.get('to') ?? '');
    expect(to.getTime() - from.getTime()).toBe(24 * 60 * 60 * 1000);
    expect(filterQuery({}).toString()).toBe('');
  });

  it('writes values as text', () => {
    expect(valueText(undefined)).toBe('—');
    expect(valueText('')).toBe('—');
    expect(valueText(true)).toBe('true');
    expect(valueText(['a', 'b'])).toBe('a, b');
    expect(valueText({ a: 1 })).toBe('{"a":1}');
  });

  it('lists each person who acted once', () => {
    const e = (id: string | null, label: string) =>
      ({ actorId: id, actorLabel: label }) as Parameters<typeof actorsOf>[0][number];
    expect(actorsOf([e('2', 'Zoe'), e('1', 'Ana'), e('2', 'Zoe'), e(null, 'Omni')])).toEqual([
      { id: '1', label: 'Ana' },
      { id: '2', label: 'Zoe' },
    ]);
  });
});
