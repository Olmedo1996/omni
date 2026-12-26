import { describe, expect, it } from 'vitest';

import { type AttributeDefinition, changeFor, inputText, keyFromName, keyProblem, readInput } from './attribute';
import {
  decodeFilter,
  encodeFilter,
  fieldsOf,
  isComplete,
  opsFor,
  prune,
  sameFilter,
  valueCount,
  without,
} from './filter';
import { groupViews } from './view';

const def = (over: Partial<AttributeDefinition> = {}): AttributeDefinition => ({
  id: 'a1',
  model: 'contact',
  key: 'plan',
  name: 'Plan',
  type: 'text',
  description: '',
  options: [],
  requiredToResolve: false,
  resolveInboxIds: [],
  version: 1,
  ...over,
});

describe('keys (spec 0038 §5)', () => {
  it('proposes a key from the name, without accents or little words', () => {
    expect(keyFromName('Número de pedido')).toBe('numero_pedido');
    expect(keyFromName('  Plan  Pro! ')).toBe('plan_pro');
    expect(keyFromName('2 contacto')).toBe('contacto');
    expect(keyFromName('x'.repeat(50))).toHaveLength(40);
  });

  it('refuses an empty, malformed or standard key', () => {
    expect(keyProblem('contact', '')).toBe('required');
    expect(keyProblem('contact', '1plan')).toBe('invalid');
    expect(keyProblem('contact', 'Plan')).toBe('invalid');
    expect(keyProblem('contact', 'email')).toBe('reserved');
    expect(keyProblem('conversation', 'priority')).toBe('reserved');
    expect(keyProblem('contact', 'priority')).toBeNull();
    expect(keyProblem('contact', 'a'.repeat(41))).toBe('too_long');
  });
});

describe('values by type', () => {
  it('reads a number, a date, a link and an option, and empty removes the value', () => {
    expect(readInput(def({ type: 'number' }), ' 12.5 ')).toEqual({ value: 12.5 });
    expect(readInput(def({ type: 'number' }), 'doce')).toEqual({ problem: 'number' });
    expect(readInput(def({ type: 'date' }), '2026-12-21')).toEqual({ value: '2026-12-21' });
    expect(readInput(def({ type: 'date' }), '21/12/2026')).toEqual({ problem: 'date' });
    expect(readInput(def({ type: 'link' }), 'http://x.com')).toEqual({ problem: 'link' });
    expect(readInput(def({ type: 'link' }), 'https://x.com/a')).toEqual({ value: 'https://x.com/a' });
    const list = def({ type: 'list', options: [{ id: 'o1', label: 'Pro' }] });
    expect(readInput(list, 'o1')).toEqual({ value: 'o1' });
    expect(readInput(list, 'Pro')).toEqual({ problem: 'option' });
    expect(readInput(def(), '   ')).toEqual({ value: null });
    expect(readInput(def({ type: 'checkbox' }), 'true')).toEqual({ value: true });
  });

  it('shows a stored value in its control and saves one key at a time', () => {
    expect(inputText(def({ type: 'number' }), 12)).toBe('12');
    expect(inputText(def({ type: 'checkbox' }), false)).toBe('false');
    expect(inputText(def(), null)).toBe('');
    expect(changeFor('plan', 'o1')).toEqual({ set: { plan: 'o1' }, unset: [] });
    expect(changeFor('plan', null)).toEqual({ set: {}, unset: ['plan'] });
  });
});

describe('filter (spec 0038 §5.8)', () => {
  const plan = def({ type: 'list', options: [{ id: 'o1', label: 'Pro' }] });

  it('goes to the address and back, and ignores what is not a filter', () => {
    const f = { conditions: [{ field: 'priority', op: 'is' as const, values: ['high', 'urgent'] }] };
    expect(decodeFilter(encodeFilter(f))).toEqual(f);
    expect(encodeFilter(null)).toBeUndefined();
    expect(encodeFilter({ conditions: [] })).toBeUndefined();
    expect(decodeFilter('nope')).toBeNull();
    expect(decodeFilter('{"conditions":[{"field":"x","op":"bogus"}]}')).toBeNull();
    expect(sameFilter(f, decodeFilter(encodeFilter(f)))).toBe(true);
    expect(without(f, 0)).toBeNull();
  });

  it('offers the standard fields, then the attributes of the conversation and of its contact', () => {
    const fields = fieldsOf('conversation', [def({ model: 'conversation', key: 'order', name: 'Pedido' })], [plan]);
    expect(fields.map((f) => f.field)).toEqual([
      'inbox',
      'assignee',
      'team',
      'priority',
      'tag',
      'sla',
      'created_at',
      'last_activity_at',
      'attr.order',
      'contact.attr.plan',
    ]);
    expect(fieldsOf('contact', [plan]).map((f) => f.field)).toEqual(['created_at', 'blocked', 'channel', 'attr.plan']);
  });

  it('asks each operator for the values it needs', () => {
    expect(opsFor('list')).toEqual(['is', 'is_not', 'set', 'not_set']);
    expect(valueCount('between')).toBe(2);
    expect(isComplete({ field: 'priority', op: 'is', values: [] }, 'priority')).toBe(false);
    expect(isComplete({ field: 'priority', op: 'is', values: ['high'] }, 'priority')).toBe(true);
    expect(isComplete({ field: 'created_at', op: 'between', values: ['2026-01-01', ''] }, 'time')).toBe(false);
    expect(isComplete({ field: 'attr.plan', op: 'set', values: [] }, 'list')).toBe(true);
    expect(isComplete({ field: 'blocked', op: 'is', values: ['true', 'false'] }, 'bool')).toBe(false);
  });

  it('drops the conditions on attributes that no longer exist and says how many', () => {
    const f = {
      conditions: [
        { field: 'attr.gone', op: 'set' as const, values: [] },
        { field: 'attr.plan', op: 'is' as const, values: ['o1'] },
        { field: 'blocked', op: 'is' as const, values: ['true'] },
      ],
    };
    const out = prune(f, fieldsOf('contact', [plan]));
    expect(out.dropped).toBe(1);
    expect(out.filter.conditions.map((c) => c.field)).toEqual(['attr.plan', 'blocked']);
  });
});

describe('views', () => {
  it('lists personal views first, then the company ones, each by name', () => {
    const v = (id: string, name: string, shared: boolean) => ({
      id,
      name,
      shared,
      type: 'conversation' as const,
      filter: { conditions: [] },
    });
    const g = groupViews([v('1', 'Zeta', false), v('2', 'Alfa', true), v('3', 'Beta', false)]);
    expect(g.mine.map((x) => x.name)).toEqual(['Beta', 'Zeta']);
    expect(g.shared.map((x) => x.name)).toEqual(['Alfa']);
  });
});
