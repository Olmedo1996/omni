import { describe, expect, it } from 'vitest';

import { firstSteps, progress } from './steps';

describe('firstSteps', () => {
  it('reads each step from what the company has, the AI being optional', () => {
    const steps = firstSteps({ inboxes: 1, people: 1, teams: 0, replies: 3, aiProviders: 0 });
    expect(steps.map((s) => [s.key, s.done, s.optional])).toEqual([
      ['channel', true, false],
      ['invite', false, false],
      ['team', false, false],
      ['replies', true, false],
      ['ai', false, true],
    ]);
    expect(progress(steps)).toEqual({ done: 2, total: 4 });
  });

  it('counts a pending invitation as inviting someone and leaves what loads unmarked', () => {
    const steps = firstSteps({ people: 2 });
    expect(steps.find((s) => s.key === 'invite')?.done).toBe(true);
    expect(steps.find((s) => s.key === 'channel')).toMatchObject({ done: false, pending: true });
  });
});
