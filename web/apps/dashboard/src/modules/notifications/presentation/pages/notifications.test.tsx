import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0030 in the panel: the bell, the center and the preferences page.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: false,
};
const ANA = '0193a6a4-0000-7000-8000-000000000001';
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const notice = (id: string, reason: string, read = false, count = 1) => ({
  id,
  conversation_id: `k-${id}`,
  conversation_number: 7,
  inbox_id: 'i1',
  contact_id: 'p1',
  reason,
  count,
  read,
  actor: { type: 'user', id: ANA },
  last_activity_at: new Date(Date.now() - 5 * 60_000).toISOString(),
});
const media = (in_app: boolean, email: boolean, push: boolean) => ({ in_app, email, push });
const PREFS = {
  types: {
    assigned: media(true, true, true),
    new_message: media(true, false, true),
    new_conversation: media(false, false, false),
    mention: media(true, true, true),
    sla_missed: media(true, true, true),
    reminder: media(true, true, true),
    order_paid: media(true, false, true),
  },
  sound: { mode: 'mine', always: false },
};

function base(unread = 2) {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: unread })),
    http.get('*/api/v1/notifications/preferences', () => HttpResponse.json(PREFS)),
    http.get('*/api/v1/notifications/push-config', () => HttpResponse.json({ public_key: null })),
    http.get('*/api/v1/notifications', ({ request }) => {
      const status = new URL(request.url).searchParams.get('status');
      const items = [notice('n1', 'assigned'), notice('n2', 'mention'), notice('n3', 'new_message', true, 3)];
      return HttpResponse.json({
        items: status === 'unread' ? items.filter((n) => !n.read) : items,
        next_cursor: null,
      });
    }),
    http.get('*/api/v1/contacts/p1', () =>
      HttpResponse.json({
        id: 'p1',
        name: 'Beto Ruiz',
        email: null,
        phone: null,
        blocked: false,
        deleted: false,
        erased: false,
        version: 1,
        identities: [],
        created_at: '2026-12-01T10:00:00Z',
        updated_at: '2026-12-01T10:00:00Z',
      }),
    ),
    http.get('*/api/v1/inboxes/i1', () => HttpResponse.json({}, { status: 404 })),
    http.get('*/api/v1/tenant/members', () =>
      HttpResponse.json({
        items: [
          {
            user_id: ANA,
            display_name: 'Ana Gómez',
            email: 'ana@example.com',
            role: 'agent',
            joined_at: '2026-12-01T10:00:00Z',
          },
        ],
      }),
    ),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('the bell and the center (spec 0030)', () => {
  it('shows the unread count, lists why and marks everything read', async () => {
    let readAll = 0;
    server.use(
      ...base(),
      http.post('*/api/v1/notifications/read-all', () => {
        readAll++;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/notifications');
    const bell = await screen.findByRole('button', { name: 'Avisos: 2 sin leer' });
    await waitFor(() => expect(document.title.startsWith('(2) ')).toBe(true));
    await user.click(bell);
    const center = await screen.findByRole('dialog', { name: 'Avisos' });
    expect(await within(center).findByText('Te asignaron esta conversación')).toBeInTheDocument();
    expect(await within(center).findByText('Ana Gómez te mencionó')).toBeInTheDocument();
    expect((await within(center).findAllByText('#7 · Beto Ruiz')).length).toBe(2);
    await user.click(within(center).getByRole('tab', { name: 'Todas' }));
    expect(await within(center).findByText('3 mensajes nuevos')).toBeInTheDocument();
    await user.click(within(center).getByRole('button', { name: 'Marcar todo como leído' }));
    await waitFor(() => expect(readAll).toBe(1));
  });

  it('opens a notice: marks it read and goes to the conversation', async () => {
    const read: string[] = [];
    server.use(
      ...base(1),
      http.post('*/api/v1/notifications/:id/read', ({ params }) => {
        read.push(String(params.id));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderApp('/settings/notifications');
    await user.click(await screen.findByRole('button', { name: 'Avisos: 1 sin leer' }));
    const center = await screen.findByRole('dialog', { name: 'Avisos' });
    await user.click(await within(center).findByText('Te asignaron esta conversación'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/c/k-n1'));
    expect(read).toEqual(['n1']);
  });
});

describe('notification preferences (spec 0030 §9)', () => {
  it('saves the kinds by medium and the sound, and explains push and email', async () => {
    const saved: unknown[] = [];
    server.use(
      ...base(0),
      http.put('*/api/v1/notifications/preferences', async ({ request }) => {
        const body = await request.json();
        saved.push(body);
        return HttpResponse.json(body);
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/notifications');
    expect(await screen.findByText(/Tu correo no está verificado/)).toBeInTheDocument();
    expect(
      await screen.findByText(/Este navegador no puede recibir avisos push|no tiene configurados/),
    ).toBeInTheDocument();
    await user.click(
      await screen.findByRole('checkbox', { name: 'Conversación nueva sin asignar en mis bandejas por Panel' }),
    );
    await user.click(screen.getByRole('radio', { name: 'Todos' }));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toMatchObject({
      types: { new_conversation: { in_app: true, email: false, push: false } },
      sound: { mode: 'all', always: false },
    });
    expect(await screen.findByText('Preferencias guardadas.')).toBeInTheDocument();
  });
});
