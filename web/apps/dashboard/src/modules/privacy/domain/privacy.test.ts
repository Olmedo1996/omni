import { describe, expect, it } from 'vitest';

import { checkCustomRules, type HistoryReview, redactionLabel, reviewStep } from './privacy';

describe('privacy domain (spec 0066)', () => {
  it('checks the company rules before they are sent', () => {
    expect(
      checkCustomRules([
        { id: '', name: 'Pedido', pattern: 'PED-\\d{6}' },
        { id: '', name: ' ', pattern: 'x' },
        { id: '', name: 'Sin', pattern: '' },
        { id: '', name: 'a'.repeat(61), pattern: 'x' },
        { id: '', name: 'Largo', pattern: 'x'.repeat(301) },
      ]),
    ).toEqual({ 1: 'name_required', 2: 'pattern_required', 3: 'name_too_long', 4: 'pattern_too_long' });
  });

  it('names the kinds a message lists', () => {
    expect(redactionLabel('card')).toEqual({ builtin: 'card' });
    expect(redactionLabel('manual')).toEqual({ builtin: 'manual' });
    expect(redactionLabel('custom:Pedido')).toEqual({ custom: 'Pedido' });
  });

  it('counts the stages a review of the history finished (spec 0066 §4.6)', () => {
    const r: HistoryReview = {
      id: 'r',
      status: 'running',
      stage: 'messages',
      scanned: 0,
      changed: 0,
      changedOther: 0,
      createdAt: '',
      finishedAt: null,
    };
    expect(reviewStep(r)).toBe(0);
    expect(reviewStep({ ...r, stage: 'readings' })).toBe(2);
    expect(reviewStep({ ...r, stage: 'done', status: 'done' })).toBe(3);
  });
});
