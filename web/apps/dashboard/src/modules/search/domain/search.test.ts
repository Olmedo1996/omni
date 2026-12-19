import { describe, expect, it } from 'vitest';

import { addRecent, hasFilters, highlight, NO_FILTERS, searchable, since } from './search';

describe('search domain (spec 0032)', () => {
  it('sends a text only from 2 characters, or a number', () => {
    expect(searchable(' a ')).toBe('');
    expect(searchable('ab')).toBe('ab');
    expect(searchable('7')).toBe('7');
    expect(searchable('#1532')).toBe('#1532');
    expect(searchable('x'.repeat(300))).toHaveLength(200);
  });

  it('keeps the last 5 searches without repeats', () => {
    let list: string[] = [];
    for (const q of ['uno', 'dos', 'tres', 'cuatro', 'cinco', 'seis']) list = addRecent(list, q);
    expect(list).toEqual(['seis', 'cinco', 'cuatro', 'tres', 'dos']);
    expect(addRecent(list, 'TRES')).toEqual(['TRES', 'seis', 'cinco', 'cuatro', 'dos']);
    expect(addRecent(list, 'x')).toEqual(list);
  });

  it('splits a snippet into marked parts, ignoring bad ranges', () => {
    const parts = highlight({
      text: 'mi pedido 4412',
      cutStart: false,
      cutEnd: false,
      ranges: [
        { start: 10, end: 14 },
        { start: 3, end: 9 },
        { start: 5, end: 8 },
        { start: 20, end: 30 },
      ],
    });
    expect(parts).toEqual([
      { text: 'mi ', mark: false },
      { text: 'pedido', mark: true },
      { text: ' ', mark: false },
      { text: '4412', mark: true },
    ]);
  });

  it('tells filters and date ranges', () => {
    expect(hasFilters(NO_FILTERS)).toBe(false);
    expect(hasFilters({ ...NO_FILTERS, statuses: ['open'] })).toBe(true);
    const now = new Date('2026-12-19T12:00:00Z');
    expect(since('any', now)).toBeNull();
    expect(since('7d', now)?.toISOString()).toBe('2026-12-12T12:00:00.000Z');
  });
});
