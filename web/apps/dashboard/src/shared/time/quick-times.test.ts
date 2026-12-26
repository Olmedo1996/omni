import { describe, expect, it } from 'vitest';

import { fromLocalInput, quickTime, toLocalInput } from './quick-times';

describe('quickTime', () => {
  // Friday 26 December 2026, 15:30 local time.
  const now = new Date(2026, 11, 26, 15, 30);

  it('adds hours', () => {
    expect(quickTime('in1h', now).getTime() - now.getTime()).toBe(3_600_000);
    expect(quickTime('in3h', now).getHours()).toBe(18);
  });

  it('is tomorrow at 9', () => {
    const d = quickTime('tomorrow9', now);
    expect([d.getDate(), d.getHours(), d.getMinutes()]).toEqual([27, 9, 0]);
  });

  it('is next Monday at 9, a week ahead on a Monday', () => {
    expect(quickTime('monday9', now).getDate()).toBe(28);
    const monday = new Date(2026, 11, 28, 10, 0);
    expect(quickTime('monday9', monday).getDate()).toBe(4);
  });

  it('round-trips the local input value', () => {
    expect(toLocalInput(now)).toBe('2026-12-26T15:30');
    expect(fromLocalInput('2026-12-26T15:30')?.getTime()).toBe(now.getTime());
    expect(fromLocalInput('')).toBeNull();
  });
});
