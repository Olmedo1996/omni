import { describe, expect, it } from 'vitest';

import { dueProblem, type Reminder, sortForPanel } from './reminder';

const r = (id: string, status: Reminder['status'], at: number): Reminder => ({
  id,
  conversationId: 'c',
  userId: 'u',
  createdBy: 'u',
  dueAt: new Date(at),
  note: '',
  onlyIfNoReply: false,
  status,
  notifiedAt: null,
  doneAt: null,
});

describe('reminders', () => {
  const now = new Date(1_000_000_000_000);

  it('checks the time window', () => {
    expect(dueProblem(new Date(now.getTime() + 60_000), now)).toBe('too_soon');
    expect(dueProblem(new Date(now.getTime() + 3_600_000), now)).toBeNull();
    expect(dueProblem(new Date(now.getTime() + 400 * 86_400_000), now)).toBe('too_late');
  });

  it('puts pending first, by time', () => {
    const out = sortForPanel([r('d', 'done', 1), r('p2', 'pending', 9), r('u', 'due', 2), r('p1', 'pending', 5)]);
    expect(out.map((x) => x.id)).toEqual(['p1', 'p2', 'u', 'd']);
  });
});
