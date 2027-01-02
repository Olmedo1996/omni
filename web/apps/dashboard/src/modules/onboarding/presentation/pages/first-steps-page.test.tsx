import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, within } from '@testing-library/react';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0071: an admin of a new company sees what is left to set up, each step marked from what
// the company has, with a link to where it is done.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';

function base(inboxes: unknown[]) {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/tenant', () =>
      HttpResponse.json({
        id: ACME,
        name: 'Acme',
        default_locale: 'es',
        time_zone: 'UTC',
        version: 1,
        my_role: 'admin',
      }),
    ),
    http.get('*/api/v1/tenant/members', () =>
      HttpResponse.json({
        items: [
          {
            user_id: ME.id,
            email: ME.email,
            display_name: ME.display_name,
            role: 'admin',
            joined_at: '2027-01-01T00:00:00Z',
          },
        ],
      }),
    ),
    http.get('*/api/v1/tenant/invitations', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: inboxes })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/replies', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
    http.get('*/api/v1/me/call-availability', () => HttpResponse.json({ accepts_calls: false })),
    http.get('*/api/v1/calls/live', () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('Primeros pasos (spec 0071)', () => {
  it('lists the steps with what is left and links each one to where it is done', async () => {
    server.use(...base([]));
    renderApp('/settings/start');
    expect(await screen.findByRole('heading', { name: 'Primeros pasos', level: 1 })).toBeInTheDocument();
    expect(await screen.findByText('0 de 4 pasos listos')).toBeInTheDocument();
    const channel = screen.getByRole('listitem', { name: 'Conecta un canal' });
    expect(within(channel).getByRole('link', { name: 'Empezar' })).toHaveAttribute('href', '/settings/inboxes/new');
    expect(within(screen.getByRole('listitem', { name: 'Conecta la IA' })).getByText('Opcional')).toBeInTheDocument();
  });

  it('points an admin with no channel from the inbox to the first steps', async () => {
    server.use(
      ...base([]),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [] })),
    );
    renderApp('/');
    expect(await screen.findByRole('link', { name: /Mira los primeros pasos/ })).toHaveAttribute(
      'href',
      '/settings/start',
    );
  });
});
