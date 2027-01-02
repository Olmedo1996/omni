import { describe, expect, it } from 'vitest';

import { assistConflict, fieldsFor, idleAmount, idleHours, opsOf, valueKind } from './automation';

describe('rule actions (spec 0048)', () => {
  it('refuses «Atender con IA» with an action that gives the conversation to someone or closes it', () => {
    expect(assistConflict([{ type: 'ai_assist' }, { type: 'add_tags', tags: ['ia'] }])).toBe(false);
    expect(assistConflict([{ type: 'ai_assist' }, { type: 'resolve' }])).toBe(true);
    expect(assistConflict([{ type: 'auto_assign' }, { type: 'ai_assist' }])).toBe(true);
    expect(assistConflict([{ type: 'resolve' }])).toBe(false);
  });
});

describe('customer tone in rules (spec 0075)', () => {
  it('lets every event test the tone, with its four values or absent', () => {
    expect(fieldsFor('tone_changed')).toContain('tone');
    expect(fieldsFor('message_received')).toContain('tone');
    expect(fieldsFor('tone_changed')).not.toContain('csat_rating');
    expect(opsOf('tone')).toEqual(['in', 'not_in', 'absent']);
    expect(valueKind('tone', 'in')).toBe('tones');
    expect(valueKind('tone', 'absent')).toBe('none');
  });
});

describe('deal stage in rules (spec 0077)', () => {
  it('lets only deal_stage_changed test the stage, in or not in some stages', () => {
    expect(fieldsFor('deal_stage_changed')).toContain('deal_stage');
    expect(fieldsFor('conversation_created')).not.toContain('deal_stage');
    expect(fieldsFor('deal_stage_changed')).not.toContain('message.text');
    expect(opsOf('deal_stage')).toEqual(['in', 'not_in']);
    expect(valueKind('deal_stage', 'in')).toBe('stages');
  });
});

describe('idle time of the automatic close (spec 0082)', () => {
  it('reads whole days as days', () => {
    expect(idleAmount(72)).toEqual({ amount: 3, unit: 'days' });
    expect(idleAmount(36)).toEqual({ amount: 36, unit: 'hours' });
  });
  it('bounds it between 1 hour and 90 days', () => {
    expect(idleHours(90, 'days')).toBe(2160);
    expect(idleHours(91, 'days')).toBeNull();
    expect(idleHours(0, 'hours')).toBeNull();
    expect(idleHours(1.5, 'hours')).toBeNull();
  });
});
