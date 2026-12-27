import { describe, expect, it } from 'vitest';

import {
  actionsOf,
  draftOf,
  fillPreview,
  insertField,
  mailPreview,
  minutesFor,
  parseWords,
  percent,
  unknownFields,
  variablesComplete,
  variablesOf,
} from './campaign';

describe('campaigns (spec 0059)', () => {
  it('offers the state changes the backend allows', () => {
    expect(actionsOf('draft')).toEqual(['schedule']);
    expect(actionsOf('running')).toEqual(['pause', 'cancel']);
    expect(actionsOf('paused')).toEqual(['resume', 'cancel']);
    expect(actionsOf('completed')).toEqual([]);
  });

  it('reads the variables of a template and checks they all have a value', () => {
    expect(variablesOf('Hola {{1}}, tu pedido {{2}} y {{1}} {{ first_name }}')).toEqual(['1', '2', 'first_name']);
    expect(variablesComplete(['1', '2'], { '1': { field: 'first_name' }, '2': { text: ' ' } })).toBe(false);
    expect(variablesComplete(['1', '2'], { '1': { field: 'first_name' }, '2': { text: 'A-1' } })).toBe(true);
  });

  it('previews the body with the fields named and the texts in place', () => {
    const body = 'Hola {{1}}, tu pedido {{2}} está listo. {{3}}';
    expect(fillPreview(body, { '1': { field: 'first_name' }, '2': { text: 'A-1' } }, (f) => f.toUpperCase())).toBe(
      'Hola [FIRST_NAME], tu pedido A-1 está listo. {{3}}',
    );
  });

  it('counts shares, minutes at the pace and the words of a list', () => {
    expect(percent(1, 3)).toBe(33);
    expect(percent(1, 0)).toBeNull();
    expect(minutesFor(121, 60)).toBe(3);
    expect(minutesFor(0, 60)).toBe(0);
    expect(parseWords(' baja, STOP\n,  cancelar ')).toEqual(['baja', 'STOP', 'cancelar']);
  });

  it('opens a campaign without a filter as every contact', () => {
    const d = draftOf({
      id: 'c',
      name: 'n',
      inboxId: 'i',
      channel: 'whatsapp',
      emailSubject: '',
      emailBody: '',
      templateName: 't',
      templateLanguage: 'es',
      variables: {},
      audienceFilter: '{"conditions":[]}',
      consentMode: 'granted',
      ratePerMinute: 60,
      status: 'draft',
      scheduledAt: null,
      startedAt: null,
      finishedAt: null,
      pauseReason: null,
      version: 1,
      createdAt: new Date(),
    });
    expect(d.audienceFilter).toBe('');
  });

  it('checks the contact fields a mail names and shows them by name', () => {
    expect(unknownFields('Hola {{first_name}}, {{ attr.plan }} y {{secreto}} {{secreto}} {{1}}')).toEqual(['secreto']);
    expect(unknownFields('Sin campos {nada}')).toEqual([]);
    expect(mailPreview('Hola {{ first_name }}, {{otro}}', (f) => f.toUpperCase())).toBe('Hola [FIRST_NAME], {{otro}}');
  });

  it('puts a field where the cursor is, or at the end', () => {
    expect(insertField('Hola !', 'first_name', 5)).toEqual({ text: 'Hola {{first_name}}!', cursor: 19 });
    expect(insertField('Hola', 'name')).toEqual({ text: 'Hola{{name}}', cursor: 12 });
  });
});
