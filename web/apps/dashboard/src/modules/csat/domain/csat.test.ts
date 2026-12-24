import { describe, expect, it } from 'vitest';

import { checkSettings, latestRating, type Settings, splitTags, toCSV } from './csat';

const base: Settings = { enabled: true, message: '', windowDays: 7, tagRule: 'none', tags: [], version: 0 };

describe('survey settings (spec 0042 §5)', () => {
  it('passes the defaults and checks the window, the text and the tags', () => {
    expect(checkSettings(base)).toEqual({});
    expect(checkSettings({ ...base, windowDays: 0 })).toEqual({ window: 'invalid' });
    expect(checkSettings({ ...base, windowDays: 91 })).toEqual({ window: 'invalid' });
    expect(checkSettings({ ...base, message: 'x'.repeat(501) })).toEqual({ message: 'too_long' });
    expect(checkSettings({ ...base, tagRule: 'any', tags: [] })).toEqual({ tags: 'required' });
    expect(checkSettings({ ...base, tagRule: 'none_of', tags: ['vip'] })).toEqual({});
  });

  it('splits tags by comma, lower case and once each', () => {
    expect(splitTags(' VIP, ventas ,vip,, ')).toEqual(['vip', 'ventas']);
  });
});

describe('the newest rating of a conversation', () => {
  it('skips surveys without an answer', () => {
    const at = new Date('2026-12-24T10:00:00Z');
    const answered = {
      id: 'b',
      sentAt: at,
      expiresAt: at,
      assigneeId: null,
      response: { rating: 4 as const, comment: '', createdAt: at, updatedAt: at },
    };
    expect(latestRating([{ ...answered, id: 'a', response: null }, answered])?.id).toBe('b');
    expect(latestRating([])).toBeNull();
  });
});

describe('the CSV of the answers', () => {
  it('quotes commas, quotes and cells that a spreadsheet would run as formulas', () => {
    expect(
      toCSV(
        ['a', 'b'],
        [
          ['x, y', '=SUM(A1)'],
          ['"hi"', 3],
        ],
      ),
    ).toBe('a,b\r\n"x, y","=SUM(A1)"\r\n"""hi""",3\r\n');
  });
});
