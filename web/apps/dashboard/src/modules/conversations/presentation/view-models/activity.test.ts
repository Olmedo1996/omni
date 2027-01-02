import i18next from 'i18next';
import { beforeAll, describe, expect, it } from 'vitest';

import '@/shared/i18n';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import type { Activity } from '../../domain/timeline';
import { activityText } from './activity';

const a = (over: Partial<Activity>): Activity => ({
  id: 'e',
  kind: 'resolved',
  at: new Date(0),
  actorType: 'user',
  actorId: 'u1',
  actorLabel: null,
  targetId: null,
  reason: null,
  rating: null,
  fields: [],
  ...over,
});
const names = {
  people: new Map([
    ['u1', 'Ana'],
    ['u2', 'Beto'],
  ]),
  teams: new Map([['t1', 'Ventas']]),
  me: 'u2',
};

describe('activityText', () => {
  beforeAll(() => i18next.changeLanguage('es'));

  it('names who acted and who received it', () => {
    const t = i18next.t.bind(i18next);
    expect(activityText(t, a({}), names)).toBe('Ana resolvió la conversación');
    expect(activityText(t, a({ kind: 'assigned', targetId: 'u2' }), names)).toBe('Ana asignó la conversación a ti');
    expect(activityText(t, a({ kind: 'team_changed', targetId: 't1' }), names)).toBe(
      'Ana pasó la conversación al equipo Ventas',
    );
    expect(activityText(t, a({ kind: 'team_changed' }), names)).toBe('Ana sacó la conversación de su equipo');
    expect(activityText(t, a({ kind: 'claimed', actorId: 'u2' }), names)).toBe('Tomaste la conversación');
  });

  it('names rules, the contact and the reason it went back to the queue', () => {
    const t = i18next.t.bind(i18next);
    expect(activityText(t, a({ kind: 'automation_applied', actorType: 'automation', actorLabel: 'VIP' }), names)).toBe(
      'La regla «VIP» actuó en esta conversación',
    );
    // Spec 0082: the inbox's automatic close is no rule.
    expect(activityText(t, a({ kind: 'resolved', actorType: 'automation', actorLabel: 'auto_resolve' }), names)).toBe(
      'El cierre automático resolvió la conversación',
    );
    expect(activityText(t, a({ kind: 'reopened', actorType: 'contact', actorId: null }), names)).toBe(
      'El contacto reabrió la conversación',
    );
    expect(
      activityText(
        t,
        a({ kind: 'returned_to_queue', actorType: 'system', targetId: 'u1', reason: 'access_lost' }),
        names,
      ),
    ).toBe('Volvió a la cola porque Ana perdió el acceso');
    expect(activityText(t, a({ kind: 'attributes_changed', fields: ['plan', 'pais'] }), names)).toBe(
      'Ana cambió plan, pais',
    );
  });

  it('tells how a WhatsApp call went (spec 0069)', () => {
    loadLazyTexts();
    const t = i18next.t.bind(i18next);
    const ended = (fields: string[]) => activityText(t, a({ kind: 'call_ended', actorType: 'system', fields }), names);
    expect(activityText(t, a({ kind: 'call_started', actorType: 'contact', fields: ['inbound'] }), names)).toBe(
      'El cliente llamó por WhatsApp',
    );
    expect(ended(['completed', '', '75', 'u1'])).toBe('Ana atendió una llamada de 1:15');
    expect(ended(['completed', '', '42', 'u2'])).toBe('Atendiste una llamada de 0:42');
    expect(ended(['missed', 'outside_hours', '', ''])).toBe('Llamada perdida: Fuera de horario');
    expect(ended(['failed', 'provider_failed', '', ''])).toBe('La llamada falló');
  });

  it('tells how a call to the customer went and their permission (spec 0069 §9)', () => {
    loadLazyTexts();
    const t = i18next.t.bind(i18next);
    const by = (actorId: string) => ({ actorType: 'user' as const, actorId });
    expect(activityText(t, a({ kind: 'call_started', ...by('u1'), fields: ['outbound'] }), names)).toBe(
      'Ana llamó al cliente por WhatsApp',
    );
    expect(activityText(t, a({ kind: 'call_started', ...by('u2'), fields: ['outbound'] }), names)).toBe(
      'Llamaste al cliente por WhatsApp',
    );
    const ended = (actorId: string, fields: string[]) =>
      activityText(t, a({ kind: 'call_ended', ...by(actorId), fields: [...fields, 'outbound'] }), names);
    expect(ended('u1', ['completed', '', '30', 'u1'])).toBe('Ana habló 0:30 con el cliente');
    expect(ended('u2', ['completed', '', '30', 'u2'])).toBe('Hablaste 0:30 con el cliente');
    expect(ended('u1', ['no_answer', '', '', ''])).toBe('El cliente no atendió la llamada');
    expect(ended('u1', ['no_answer', 'cancelled', '', ''])).toBe('Llamada cancelada antes de que el cliente atendiera');
    expect(ended('u1', ['rejected', 'customer_rejected', '', ''])).toBe('El cliente rechazó la llamada');
    const permission = (fields: string[], actor = {}) =>
      activityText(t, a({ kind: 'call_permission', actorType: 'system', ...actor, fields }), names);
    expect(permission(['requested', '', ''], by('u1'))).toBe('Ana pidió permiso para llamar al cliente');
    expect(permission(['requested', '', ''], by('u2'))).toBe('Pediste permiso para llamar al cliente');
    expect(permission(['accepted', '2027-01-06T12:00:00Z', ''])).toMatch(/^El cliente permitió las llamadas hasta el /);
    expect(permission(['accepted', '', 'permanent'])).toBe('El cliente permitió las llamadas');
    expect(permission(['rejected', '', ''])).toBe('El cliente no permitió las llamadas');
  });
});
