import { describe, expect, it } from 'vitest';

import {
  type Card,
  changeOf,
  csvCell,
  defaultGroup,
  durationParts,
  groupsFor,
  presetRange,
  shareOf,
  toCSV,
  todayIn,
} from './reports';

const card = (metric: Card['metric'], count: number, average: number | null = null): Card => ({
  metric,
  countedBy: 'created',
  count,
  average,
  median: null,
});

describe('reports domain (spec 0033)', () => {
  it('takes today in the company time zone', () => {
    const now = new Date('2026-12-19T02:00:00Z');
    expect(todayIn('America/Argentina/Buenos_Aires', now)).toBe('2026-12-18');
    expect(todayIn('UTC', now)).toBe('2026-12-19');
    expect(todayIn('Not/AZone', now)).toBe('2026-12-19');
  });

  it('counts the last n days with today', () => {
    expect(presetRange('7', '2026-12-19')).toEqual({ from: '2026-12-13', to: '2026-12-19' });
    expect(presetRange('30', '2026-03-01')).toEqual({ from: '2026-01-31', to: '2026-03-01' });
  });

  it('allows the groupings a range can hold', () => {
    expect(groupsFor(7)).toEqual(['day']);
    expect(groupsFor(30)).toEqual(['day', 'week']);
    expect(groupsFor(90)).toEqual(['day', 'week', 'month']);
    expect(groupsFor(365)).toEqual(['week', 'month']);
    expect(defaultGroup(365)).toBe('week');
  });

  it('says whether a change is good', () => {
    expect(changeOf(card('conversations_resolved', 12), card('conversations_resolved', 10))).toEqual({
      ratio: 0.2,
      good: true,
    });
    expect(changeOf(card('first_response_time', 3, 120), card('first_response_time', 3, 60))?.good).toBe(false);
    expect(changeOf(card('conversations_reopened', 1), card('conversations_reopened', 2))?.good).toBe(true);
    expect(changeOf(card('conversations_created', 5), card('conversations_created', 0))).toBeNull();
    expect(changeOf(card('resolution_time', 0, null), card('resolution_time', 1, 30))).toBeNull();
  });

  it('splits a duration', () => {
    expect(durationParts(93_784)).toEqual({ days: 1, hours: 2, minutes: 3, seconds: 4 });
  });

  it('keeps a spreadsheet from reading a cell as a formula', () => {
    expect(csvCell('=HYPERLINK("x")')).toBe(`"'=HYPERLINK(""x"")"`);
    expect(csvCell('-3')).toBe("'-3");
    expect(csvCell(-3)).toBe("'-3");
    expect(csvCell(null)).toBe('');
    expect(toCSV(['a', 'b'], [[1, 'x,y']])).toBe('a,b\r\n1,"x,y"\r\n');
  });
});

describe('assistant report (spec 0048)', () => {
  it('gives the share of the attentions, rounded, and none without attentions', () => {
    expect(shareOf(1, 3)).toBe(33);
    expect(shareOf(2, 3)).toBe(67);
    expect(shareOf(0, 0)).toBeNull();
  });
});
