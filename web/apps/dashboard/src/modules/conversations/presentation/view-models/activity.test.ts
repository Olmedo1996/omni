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
});
