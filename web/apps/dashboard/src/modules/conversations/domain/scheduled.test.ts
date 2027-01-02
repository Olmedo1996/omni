import { describe, expect, it } from 'vitest';

import { validSendAt } from './scheduled';

describe('scheduled messages (spec 0083)', () => {
  const now = new Date(2027, 0, 1, 15, 30);

  it('takes a time from 1 minute to 180 days ahead', () => {
    expect(validSendAt(new Date(now.getTime() + 30_000), now)).toBe(false);
    expect(validSendAt(new Date(now.getTime() + 2 * 60_000), now)).toBe(true);
    expect(validSendAt(new Date(now.getTime() + 181 * 24 * 3600_000), now)).toBe(false);
  });
});
