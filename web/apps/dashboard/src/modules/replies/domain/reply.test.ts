import { describe, expect, it } from 'vitest';

import {
  buildValues,
  type CannedReply,
  rankReplies,
  render,
  slashQuery,
  unknownVariable,
  unresolvedVariables,
} from './reply';

const reply = (shortcut: string, over: Partial<CannedReply> = {}): CannedReply => ({
  options: null,
  id: `${shortcut}-${over.scope ?? 'shared'}`,
  scope: 'shared',
  shortcut,
  title: shortcut,
  body: '',
  version: 1,
  updatedAt: new Date(0),
  ...over,
});

describe('variables (spec 0024 §5.3)', () => {
  const values = buildValues({
    contactName: '  Ana María López ',
    contactEmail: '',
    agentName: 'Diego Pérez',
    inboxName: 'Soporte',
    number: 42,
  });

  it('splits the names the way the server does and leaves blanks out', () => {
    expect(values).toEqual({
      'contact.name': 'Ana María López',
      'contact.first_name': 'Ana',
      'contact.last_name': 'María López',
      'agent.name': 'Diego Pérez',
      'agent.first_name': 'Diego',
      'inbox.name': 'Soporte',
      'conversation.number': '42',
    });
  });

  it('fills known variables in one pass and keeps the missing ones marked', () => {
    const out = render(
      'Hola {{ contact.first_name }}, te escribe {{agent.name}} a {{contact.email}} {{contact.email}} {{foo}}',
      values,
    );
    expect(out.text).toBe('Hola Ana, te escribe Diego Pérez a {{contact.email}} {{contact.email}} {{foo}}');
    expect(out.missing).toEqual(['contact.email']);
  });

  it('never reads a value as another variable', () => {
    expect(render('{{contact.name}}', { 'contact.name': '{{agent.name}}', 'agent.name': 'X' }).text).toBe(
      '{{agent.name}}',
    );
  });

  it('finds what is left to fill and what is not a variable', () => {
    expect(unresolvedVariables('a {{contact.phone}} {{ contact.phone }} {{x.y}}')).toEqual(['contact.phone']);
    expect(unknownVariable('{{contact.age}}')).toBe('contact.age');
    expect(unknownVariable('{{contact.name}}')).toBeNull();
  });
});

describe('the / menu (spec 0024 §4)', () => {
  it('opens only for a / at the start of a line, before the caret', () => {
    expect(slashQuery('/hor', 4)).toEqual({ start: 0, query: 'hor' });
    expect(slashQuery('hola\n/Ho', 8)).toEqual({ start: 5, query: 'ho' });
    expect(slashQuery('hola /hor', 9)).toBeNull();
    expect(slashQuery('/hor algo', 9)).toBeNull();
  });

  it('ranks prefix, then contains, then title or text, the personal one first', () => {
    const list = [
      reply('envio', { body: 'Tu horario de entrega' }),
      reply('fuera-de-horario'),
      reply('horario'),
      reply('horario', { scope: 'personal' }),
      reply('otro'),
    ];
    expect(rankReplies(list, 'hor').map((r) => r.id)).toEqual([
      'horario-personal',
      'horario-shared',
      'fuera-de-horario-shared',
      'envio-shared',
    ]);
  });
});
