import { describe, expect, it } from 'vitest';

import { ageText } from './age';

const now = new Date('2026-12-13T12:00:00Z');
const ago = (ms: number) => new Date(now.getTime() - ms);

describe('ageText', () => {
  it('uses the largest unit that fits', () => {
    expect(ageText(ago(5 * 60_000), now, 'en')).toBe('5m ago');
    expect(ageText(ago(3 * 3_600_000), now, 'en')).toBe('3h ago');
    expect(ageText(ago(20 * 86_400_000), now, 'en')).toBe('20d ago');
  });

  it('says now under a minute and never goes negative for a clock that is ahead', () => {
    expect(ageText(ago(10_000), now, 'en')).toBe('now');
    expect(ageText(new Date(now.getTime() + 60_000), now, 'en')).toBe('now');
  });

  it('follows the language', () => {
    expect(ageText(ago(3 * 3_600_000), now, 'es')).toContain('3');
    expect(ageText(ago(3 * 3_600_000), now, 'es')).not.toBe(ageText(ago(3 * 3_600_000), now, 'en'));
  });
});
