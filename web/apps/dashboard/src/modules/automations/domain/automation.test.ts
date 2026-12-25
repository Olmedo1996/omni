import { describe, expect, it } from 'vitest';

import { assistConflict } from './automation';

describe('rule actions (spec 0048)', () => {
  it('refuses «Atender con IA» with an action that gives the conversation to someone or closes it', () => {
    expect(assistConflict([{ type: 'ai_assist' }, { type: 'add_tags', tags: ['ia'] }])).toBe(false);
    expect(assistConflict([{ type: 'ai_assist' }, { type: 'resolve' }])).toBe(true);
    expect(assistConflict([{ type: 'auto_assign' }, { type: 'ai_assist' }])).toBe(true);
    expect(assistConflict([{ type: 'resolve' }])).toBe(false);
  });
});
