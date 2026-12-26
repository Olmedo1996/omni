import { getGetMeMockHandler } from '@omni/api-client/msw';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';
import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

import { ConversationReminders } from './conversation-reminders';

// Spec 0052 in the panel: a person sets a reminder for themselves or for a colleague from the
// conversation, marks it done, and sees all theirs in «Mis recordatorios».

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const ME = '0193a6a4-0000-7000-8000-000000000002';
const ANA = '0193a6a4-0000-7000-8000-0000000000a1';
const CONV = '0193a6a4-0000-7000-8000-0000000000c1';
const R1 = '0193a6a4-0000-7000-8000-0000000000e1';

function reminder(over: Record<string, unknown> = {}) {
  return {
    id: R1,
    conversation_id: CONV,
    user_id: ME,
    created_by: ME,
    due_at: '2030-01-02T12:00:00Z',
    note: 'Enviar el presupuesto',
    only_if_no_reply: false,
    status: 'pending',
    notified_at: null,
    done_at: null,
    created_at: '2026-12-26T10:00:00Z',
    updated_at: '2026-12-26T10:00:00Z',
    ...over,
  };
}

function base() {
  return [
    realtimeHandler,
    getGetMeMockHandler({
      id: ME,
      email: 'bruno@example.com',
      display_name: 'Bruno Díaz',
      locale: 'es' as const,
      time_zone: 'UTC',
      email_verified: true,
    }),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/tenant/members', () =>
      HttpResponse.json({
        items: [
          {
            user_id: ME,
            email: 'bruno@example.com',
            display_name: 'Bruno Díaz',
            role: 'agent',
            joined_at: '2026-01-01T00:00:00Z',
          },
          {
            user_id: ANA,
            email: 'ana@example.com',
            display_name: 'Ana Gil',
            role: 'agent',
            joined_at: '2026-01-01T00:00:00Z',
          },
        ],
      }),
    ),
  ];
}

function wrap(children: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ContainerProvider container={createContainer()}>{children}</ContainerProvider>
    </QueryClientProvider>,
  );
}

describe('reminders of a conversation', () => {
  it('sets one for a colleague with a note, and marks one done', async () => {
    const user = userEvent.setup();
    let created: Record<string, unknown> | null = null;
    let changed: Record<string, unknown> | null = null;
    server.use(
      ...base(),
      http.get(`*/api/v1/conversations/${CONV}/reminders`, () => HttpResponse.json({ items: [reminder()] })),
      http.post(`*/api/v1/conversations/${CONV}/reminders`, async ({ request }) => {
        created = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(reminder({ id: 'x', user_id: ANA, note: created.note }), { status: 201 });
      }),
      http.patch(`*/api/v1/reminders/${R1}`, async ({ request }) => {
        changed = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(reminder({ status: 'done' }));
      }),
    );
    wrap(
      <ConversationReminders
        conversationId={CONV}
        people={[{ userId: ANA, displayName: 'Ana Gil' }]}
        frame={(title, body) => <section aria-label={title}>{body}</section>}
      />,
    );
    const section = await screen.findByRole('region', { name: 'Recordatorios' });
    expect(await within(section).findByText('Enviar el presupuesto')).toBeInTheDocument();

    await user.click(within(section).getByRole('button', { name: 'Recordarme' }));
    const dialog = await screen.findByRole('dialog', { name: 'Recordarme' });
    await user.click(within(dialog).getByRole('button', { name: 'En 3 horas' }));
    await user.type(within(dialog).getByLabelText('Nota (opcional)'), 'Llamar al cliente');
    await user.click(within(dialog).getByRole('combobox', { name: 'Para' }));
    await user.click(await screen.findByRole('option', { name: 'Ana Gil' }));
    await user.click(within(dialog).getByRole('checkbox', { name: 'Solo si el cliente no responde antes' }));
    const before = Date.now();
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(created).not.toBeNull());
    const body = created as unknown as Record<string, unknown>;
    expect(body.note).toBe('Llamar al cliente');
    expect(body.user_id).toBe(ANA);
    expect(body.only_if_no_reply).toBe(true);
    const ahead = new Date(String(body.due_at)).getTime() - before;
    expect(ahead).toBeGreaterThan(3 * 3_600_000 - 60_000);
    expect(ahead).toBeLessThan(3 * 3_600_000 + 60_000);
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(within(section).getAllByRole('button', { name: 'Acciones del recordatorio' })[0] as HTMLElement);
    await user.click(await screen.findByRole('menuitem', { name: 'Hecho' }));
    await waitFor(() => expect(changed).toEqual({ status: 'done' }));
  });

  it('says why a time is refused before asking the server', async () => {
    const user = userEvent.setup();
    let posted = false;
    server.use(
      ...base(),
      http.get(`*/api/v1/conversations/${CONV}/reminders`, () => HttpResponse.json({ items: [] })),
      http.post(`*/api/v1/conversations/${CONV}/reminders`, () => {
        posted = true;
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    wrap(<ConversationReminders conversationId={CONV} people={[]} frame={(_, body) => <div>{body}</div>} />);
    expect(await screen.findByText(/Sin recordatorios/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Recordarme' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByRole('combobox', { name: 'Para' })).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Otra fecha' }));
    const at = within(dialog).getByLabelText('Fecha y hora');
    await user.clear(at);
    await user.type(at, '2020-01-01T10:00');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    expect(await within(dialog).findByText('Elige una hora a 5 minutos o más de ahora.')).toBeInTheDocument();
    expect(posted).toBe(false);
  });
});

describe('Mis recordatorios', () => {
  it('lists the pending ones with their conversation', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/tenant', () =>
        HttpResponse.json({
          id: ACME,
          name: 'Acme',
          default_locale: 'es',
          time_zone: 'UTC',
          version: 1,
          my_role: 'agent',
        }),
      ),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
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
      http.get('*/api/v1/reminders', () =>
        HttpResponse.json({
          items: [{ reminder: reminder(), conversation: { id: CONV, number: 42, contact_id: 'p1', inbox_id: 'i1' } }],
          next_cursor: null,
        }),
      ),
    );
    renderApp('/reminders');
    expect(await screen.findByRole('heading', { name: 'Mis recordatorios' })).toBeInTheDocument();
    const row = await screen.findByTestId('my-reminder');
    expect(within(row).getByText('Enviar el presupuesto')).toBeInTheDocument();
    expect(await within(row).findByText('#42 · Beto Ruiz')).toBeInTheDocument();
  });
});
