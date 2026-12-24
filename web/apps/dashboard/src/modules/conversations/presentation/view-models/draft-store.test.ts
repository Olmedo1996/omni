import { beforeEach, describe, expect, it } from 'vitest';

import { DRAFT_DAYS, readDraft, resetDraftPrune, writeDraft } from './draft-store';

describe('draft store', () => {
  beforeEach(() => {
    localStorage.clear();
    resetDraftPrune();
  });

  it('keeps the reply and the note of each conversation apart', () => {
    writeDraft('u:c1', { message: 'hola', note: 'ojo' }, 1000);
    writeDraft('u:c2', { message: 'otra', note: '' }, 1000);
    expect(readDraft('u:c1', 2000)).toEqual({ message: 'hola', note: 'ojo' });
    expect(readDraft('u:c2', 2000)).toEqual({ message: 'otra', note: '' });
  });

  it('removes an empty draft and forgets old ones', () => {
    writeDraft('u:c1', { message: 'hola', note: '' }, 0);
    writeDraft('u:c1', { message: '', note: '' }, 0);
    expect(localStorage.length).toBe(0);
    writeDraft('u:c2', { message: 'vieja', note: '' }, 0);
    const later = DRAFT_DAYS * 86_400_000 + 1;
    expect(readDraft('u:c2', later)).toEqual({ message: '', note: '' });
    expect(localStorage.length).toBe(0);
  });
});
