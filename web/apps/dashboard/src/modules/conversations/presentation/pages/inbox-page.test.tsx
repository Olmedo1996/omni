import { getGetMeMockHandler } from '@omni/api-client/msw';
import { act, cleanup, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { setNarrowScreen } from '@/test/browser-apis';
import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';

const conv = (over: Record<string, unknown> = {}) => ({
  id: 'k1',
  number: 7,
  inbox_id: 'i1',
  contact_id: 'p1',
  status: 'open',
  assignee_id: null,
  last_seq: 1,
  unread: false,
  version: 3,
  last_activity_at: '2026-12-10T10:00:00Z',
  created_at: '2026-12-10T09:00:00Z',
  ...over,
});
const message = (over: Record<string, unknown> = {}) => ({
  id: 'm1',
  conversation_id: 'k1',
  seq: 1,
  direction: 'incoming',
  kind: 'message',
  body: 'Hola, necesito ayuda',
  sender_type: 'contact',
  sender_id: null,
  delivery_status: 'none',
  created_at: '2026-12-10T10:00:00Z',
  ...over,
});
const contact = {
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
};

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

function base() {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/contacts/p1', () => HttpResponse.json(contact)),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 2, unassigned: 5, open: 9, resolved: 40 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [{ tag: 'vip', uses: 4 }] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('/ (inbox)', () => {
  it('lists the conversations with the contact name and asks the backend for the filter', async () => {
    const urls: URL[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({ items: [conv({ unread: true, unread_count: 3 })] });
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    const row = await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });
    await waitFor(() => expect(row).toHaveTextContent('Beto Ruiz'));
    expect(screen.getByRole('img', { name: '3 mensajes sin leer' })).toHaveTextContent('3');
    expect(urls[0]?.searchParams.get('status')).toBe('open');

    expect(await screen.findByRole('button', { name: /^Sin asignar\s*5$/ })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /^Mías/ }));
    await waitFor(() => expect(urls.at(-1)?.searchParams.get('assignee')).toBe('me'));
  });

  it('opens a conversation, shows the thread and takes it before replying', async () => {
    let claimed = false;
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
      http.get('*/api/v1/conversations/k1', () =>
        HttpResponse.json(claimed ? conv({ assignee_id: ME.id, version: 4 }) : conv()),
      ),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [message()], has_more: false })),
      http.post('*/api/v1/conversations/k1/claim', () => {
        claimed = true;
        return HttpResponse.json(conv({ assignee_id: ME.id, version: 4 }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    expect(await screen.findByText('Hola, necesito ayuda')).toBeInTheDocument();
    expect(screen.getByText('Toma la conversación para responder.')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Tomar y responder' }));
    expect(await screen.findByRole('textbox', { name: 'Escribe tu respuesta' })).toBeInTheDocument();
  });

  it('sends with the last contact message it saw and keeps the text on a 409 new_messages', async () => {
    const sent: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv({ assignee_id: ME.id })] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv({ assignee_id: ME.id }))),
      http.get('*/api/v1/conversations/k1/messages', () =>
        HttpResponse.json({ items: [message({ seq: 4 })], has_more: false }),
      ),
      http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
        sent.push((await request.json()) as Record<string, unknown>);
        return sent.length === 1
          ? problem(409, 'new_messages')
          : HttpResponse.json(
              message({
                id: 'm2',
                seq: 5,
                direction: 'outgoing',
                sender_type: 'user',
                delivery_status: 'pending',
                body: 'Claro',
              }),
              { status: 201 },
            );
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, 'Claro');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));

    expect(await screen.findByText(/escribió mientras redactabas/)).toBeInTheDocument();
    expect(box).toHaveValue('Claro');
    expect(sent[0]).toMatchObject({ kind: 'message', body: 'Claro', last_seen_seq: 4 });

    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(box).toHaveValue(''));
    expect(sent[1]?.client_message_id).not.toBe(sent[0]?.client_message_id);
  });

  it('separates the days, groups by author, draws Markdown and shows or hides the activity (spec 0039)', async () => {
    const today = new Date();
    today.setHours(12, 0, 0, 0);
    const old = new Date(today.getTime() - 3 * 86_400_000);
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv({ assignee_id: ME.id }))),
      http.get('*/api/v1/conversations/k1/messages', () =>
        HttpResponse.json({
          items: [
            message({ id: 'm1', seq: 1, created_at: old.toISOString(), body: 'Hace días' }),
            message({ id: 'm2', seq: 2, created_at: today.toISOString(), body: 'Primero de hoy' }),
            message({
              id: 'm3',
              seq: 3,
              created_at: new Date(today.getTime() + 60_000).toISOString(),
              body: 'Seguido',
            }),
            message({
              id: 'm4',
              seq: 4,
              direction: 'outgoing',
              sender_type: 'user',
              sender_id: ME.id,
              format: 'markdown',
              body: '**Listo** y\n- uno\n- dos',
              created_at: new Date(today.getTime() + 120_000).toISOString(),
            }),
          ],
          has_more: false,
        }),
      ),
      http.get('*/api/v1/conversations/k1/events', () =>
        HttpResponse.json({
          items: [
            {
              id: 'e1',
              kind: 'claimed',
              actor_type: 'user',
              actor_id: ME.id,
              created_at: new Date(today.getTime() + 90_000).toISOString(),
            },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    await within(log).findByText('Seguido');
    expect(within(log).getByText('Hoy')).toBeInTheDocument();
    // One contact name above the two messages of the same minute: they are one group.
    expect(within(log).getAllByText('Contacto', { selector: 'span:not(.sr-only)' })).toHaveLength(2);
    expect(within(log).getByText('Listo').closest('strong')).not.toBeNull();
    expect(within(log).getByText('dos').closest('li')).not.toBeNull();
    expect(await within(log).findByText(/Tomaste la conversación/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Mostrar actividad' }));
    await waitFor(() => expect(within(log).queryByText(/Tomaste la conversación/)).not.toBeInTheDocument());
    await user.click(screen.getByRole('button', { name: 'Mostrar actividad' }));
    expect(await within(log).findByText(/Tomaste la conversación/)).toBeInTheDocument();
  });

  it('shows who took it when the claim loses the race', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv())),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
      http.post('*/api/v1/conversations/k1/claim', () => problem(409, 'already_claimed')),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('button', { name: 'Tomar y responder' }));
    expect(await screen.findByText('Otra persona acaba de tomar esta conversación.')).toBeInTheDocument();
  });
  it('shows the contact next to the open conversation', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv())),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
    );
    renderApp('/c/k1');
    const panel = await screen.findByRole('region', { name: 'Contacto' });
    expect(panel).toHaveTextContent('Beto Ruiz');
    expect(screen.getByRole('link', { name: 'Abrir ficha del contacto' })).toBeInTheDocument();
  });

  it('opens the contact in a sheet on a narrow screen and closes it with Escape (spec 0070)', async () => {
    const user = userEvent.setup();
    act(() => setNarrowScreen(true));
    try {
      server.use(
        ...base(),
        http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
        http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv())),
        http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
      );
      renderApp('/c/k1');
      const open = await screen.findByRole('button', { name: 'Ver el contacto' });
      expect(screen.queryByRole('region', { name: 'Contacto' })).not.toBeInTheDocument();
      await user.click(open);
      const sheet = await screen.findByRole('dialog', { name: 'Contacto' });
      expect(await within(sheet).findByRole('region', { name: 'Contacto' })).toHaveTextContent('Beto Ruiz');
      await user.keyboard('{Escape}');
      await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Contacto' })).not.toBeInTheDocument());
    } finally {
      act(() => setNarrowScreen(false));
    }
  });

  it("lists the contact's other conversations and remembers a folded section (spec 0039)", async () => {
    const asked: (string | null)[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', ({ request }) => {
        const contactId = new URL(request.url).searchParams.get('contact_id');
        asked.push(contactId);
        return HttpResponse.json({
          items: contactId
            ? [conv(), conv({ id: 'k0', number: 3, status: 'resolved', last_message_preview: 'La vez anterior' })]
            : [conv()],
        });
      }),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv())),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
    );
    const user = userEvent.setup();
    const first = renderApp('/c/k1');
    const previous = await screen.findByRole('region', { name: 'Conversaciones anteriores' });
    const link = await within(previous).findByRole('link', { name: /#3/ });
    expect(link).toHaveTextContent('La vez anterior');
    expect(link).toHaveAttribute('href', '/c/k0');
    expect(within(previous).queryByRole('link', { name: /#7/ })).not.toBeInTheDocument();
    expect(asked).toContain('p1');

    const info = screen.getByRole('region', { name: 'Información' });
    const details = info.querySelector('details') as HTMLDetailsElement;
    expect(details.open).toBe(true);
    await user.click(within(info).getByText('Información'));
    await waitFor(() => expect(details.open).toBe(false));
    first.queryClient.clear();
    cleanup();
    renderApp('/c/k1');
    const again = await screen.findByRole('region', { name: 'Información' });
    expect((again.querySelector('details') as HTMLDetailsElement).open).toBe(false);
  });

  it('runs an action from the command palette and moves with j and k', async () => {
    let resolved = false;
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv(), conv({ id: 'k2', number: 8 })] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv({ assignee_id: ME.id }))),
      http.get('*/api/v1/conversations/k2', () => HttpResponse.json(conv({ id: 'k2', number: 8 }))),
      http.get('*/api/v1/conversations/:id/messages', () => HttpResponse.json({ items: [], has_more: false })),
      http.post('*/api/v1/conversations/k1/resolve', () => {
        resolved = true;
        return HttpResponse.json(conv({ status: 'resolved', assignee_id: ME.id, version: 4 }));
      }),
    );
    const user = userEvent.setup();
    const { router } = renderApp('/c/k1');
    await screen.findByRole('link', { name: /^Conversación n\.º 8\b/ });

    await user.keyboard('j');
    await waitFor(() => expect(router.state.location.pathname).toBe('/c/k2'));
    await user.keyboard('k');
    await waitFor(() => expect(router.state.location.pathname).toBe('/c/k1'));

    await user.keyboard('{Control>}k{/Control}');
    const search = await screen.findByRole('textbox', { name: 'Buscar un comando…' });
    await user.type(search, 'resol');
    await user.keyboard('{Enter}');
    await waitFor(() => expect(resolved).toBe(true));
  });

  it('says why an unassigned conversation waits and changes the availability from the palette (spec 0027)', async () => {
    const sent: unknown[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/me/availability', () => HttpResponse.json({ status: 'online' })),
      http.put('*/api/v1/me/availability', async ({ request }) => {
        const body = (await request.json()) as { status: string };
        sent.push(body);
        return HttpResponse.json(body);
      }),
      http.get('*/api/v1/conversations', () =>
        HttpResponse.json({
          items: [
            conv({ waiting_reason: 'nobody_online', waiting_since: '2026-12-10T10:00:00Z' }),
            conv({ id: 'k2', number: 8, assignee_id: ME.id, waiting_reason: 'all_at_limit' }),
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/');
    const row = await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });
    expect(row).toHaveTextContent('En espera: nadie conectado');
    expect(screen.getByRole('link', { name: /^Conversación n\.º 8\b/ })).not.toHaveTextContent('En espera');

    await user.keyboard('{Control>}k{/Control}');
    const search = await screen.findByRole('textbox', { name: 'Buscar un comando…' });
    expect(screen.queryByRole('button', { name: 'Cambiar disponibilidad: En línea' })).not.toBeInTheDocument();
    await user.type(search, 'disponibilidad: ocup');
    await user.keyboard('{Enter}');
    await waitFor(() => expect(sent).toEqual([{ status: 'busy' }]));
  });

  it('does not treat j or k as shortcuts while typing, and ? opens the help', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv({ assignee_id: ME.id })] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv({ assignee_id: ME.id }))),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
    );
    const user = userEvent.setup();
    const { router } = renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, 'jk');
    expect(box).toHaveValue('jk');
    expect(router.state.location.pathname).toBe('/c/k1');

    await user.click(document.body);
    await user.keyboard('?');
    expect(await screen.findByRole('dialog', { name: 'Atajos de teclado' })).toBeInTheDocument();
  });
  it('acts with Alt keys while typing, as libredesk does (spec 0057)', async () => {
    let resolved = false;
    let assigned: unknown = null;
    let current = conv();
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [current] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(current)),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
      http.put('*/api/v1/conversations/k1/assignee', async ({ request }) => {
        assigned = await request.json();
        current = conv({ assignee_id: ME.id, version: 4 });
        return HttpResponse.json(current);
      }),
      http.post('*/api/v1/conversations/k1/resolve', () => {
        resolved = true;
        return HttpResponse.json(conv({ status: 'resolved', assignee_id: ME.id, version: 5 }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });

    // Alt + A: assigned to me, so the editor opens.
    await user.keyboard('{Alt>}a{/Alt}');
    await waitFor(() => expect(JSON.stringify(assigned)).toContain(ME.id));
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.click(box);

    // Alt + N and Alt + R: the tab changes while typing.
    await user.keyboard('{Alt>}n{/Alt}');
    expect(await screen.findByRole('button', { name: 'Nota', pressed: true })).toBeInTheDocument();
    await user.keyboard('{Alt>}r{/Alt}');
    expect(await screen.findByRole('button', { name: 'Responder', pressed: true })).toBeInTheDocument();

    await user.keyboard('{Alt>}e{/Alt}');
    await waitFor(() => expect(resolved).toBe(true));

    await user.keyboard('{Control>}/{/Control}');
    expect(await screen.findByRole('dialog', { name: 'Atajos de teclado' })).toBeInTheDocument();
  });
  it('renders only the rows that fit on screen when the list is long', async () => {
    const many = Array.from({ length: 300 }, (_, i) => conv({ id: `k${i}`, number: i + 1 }));
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: many })),
    );
    renderApp('/');
    await screen.findByRole('link', { name: /^Conversación n\.º 1\b/ });
    const rows = screen.getAllByRole('link', { name: /^Conversación n\.º/ });
    expect(rows.length).toBeGreaterThan(5);
    expect(rows.length).toBeLessThan(80);
  });

  it('marks the upset and urgent customers, filters them and says why (spec 0058)', async () => {
    const urls: URL[] = [];
    const upset = {
      value: 'negative',
      urgent: true,
      reason: 'El cliente está molesto',
      at: '2026-12-10T10:01:00Z',
    };
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({
          items: [
            conv({ tone: upset, priority: 'urgent' }),
            conv({
              id: 'k2',
              number: 8,
              tone: { value: 'positive', urgent: false, reason: 'El cliente agradece', at: '2026-12-10T10:01:00Z' },
            }),
          ],
        });
      }),
      http.get('*/api/v1/conversations/k1', () =>
        HttpResponse.json(conv({ tone: upset, priority: 'urgent', assignee_id: ME.id })),
      ),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [message()], has_more: false })),
      http.get('*/api/v1/conversations/k1/events', () =>
        HttpResponse.json({
          items: [
            {
              id: 'e1',
              kind: 'tone_priority_raised',
              actor_type: 'system',
              actor_id: null,
              fields: ['none', 'urgent'],
              created_at: '2026-12-10T10:01:00Z',
            },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/');
    const row = await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });
    expect(await within(row).findByText('Urgente: El cliente está molesto')).toBeInTheDocument();
    // A happy customer shows nothing.
    const calm = screen.getByRole('link', { name: /^Conversación n\.º 8\b/ });
    expect(within(calm).queryByTestId('tone-chip')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Molestos o urgentes' }));
    await waitFor(() => expect(urls.at(-1)?.searchParams.get('tone')).toBe('upset'));
    expect(urls.at(-1)?.searchParams.get('status')).toBe('open');

    await user.click(await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ }));
    expect(await screen.findByTestId('tone-line')).toHaveTextContent(
      'Tono del cliente: Molesto y con urgencia. El cliente está molesto',
    );
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    expect(
      await within(log).findByText(/La IA subió la prioridad de Sin prioridad a Urgente por el tono del cliente/),
    ).toBeInTheDocument();
  });

  it('shows the preview, priority, tags and age in each row', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () =>
        HttpResponse.json({
          items: [
            conv({
              last_message_preview: 'Hola, necesito ayuda',
              last_message_direction: 'incoming',
              priority: 'high',
              tags: ['vip', 'facturación', 'a', 'b'],
            }),
            conv({
              id: 'k2',
              number: 8,
              last_message_preview: 'Claro, te ayudo',
              last_message_direction: 'outgoing',
            }),
          ],
        }),
      ),
    );
    renderApp('/');
    const row = await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });
    expect(row).toHaveTextContent('Hola, necesito ayuda');
    expect(within(row).getByRole('img', { name: 'Prioridad Alta' })).toBeInTheDocument();
    expect(row).toHaveTextContent('vip');
    expect(row).toHaveTextContent('+1');
    const answered = screen.getByRole('link', { name: /^Conversación n\.º 8\b/ });
    expect(within(answered).getByLabelText('Respondiste tú o tu equipo')).toBeInTheDocument();
    expect(within(answered).queryByRole('img', { name: /Prioridad/ })).not.toBeInTheDocument();
  });

  it('shows the subject, the wait, the unread count and opens the row actions with a right click (spec 0039)', async () => {
    let resolvedWith: string | null = null;
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () =>
        HttpResponse.json({
          items: [
            conv({
              unread: true,
              unread_count: 99,
              subject: 'Pedido 42',
              awaiting_reply_since: new Date(Date.now() - 2 * 3_600_000).toISOString(),
            }),
          ],
        }),
      ),
      http.post('*/api/v1/conversations/k1/resolve', ({ request }) => {
        resolvedWith = request.headers.get('if-match');
        return HttpResponse.json(conv({ status: 'resolved', version: 4 }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    const row = await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });
    expect(row).toHaveTextContent('Pedido 42');
    expect(within(row).getByRole('img', { name: 'Más de 99 mensajes sin leer' })).toHaveTextContent('99+');
    expect(row).toHaveTextContent(/Espera respuesta desde hace \d+ h/);
    await user.pointer({ keys: '[MouseRight]', target: row });
    await user.click(await screen.findByRole('menuitem', { name: 'Resolver' }));
    await waitFor(() => expect(resolvedWith).not.toBeNull());
  });

  it('changes the priority with the version it read and edits the tags as a whole set', async () => {
    const calls: { url: string; ifMatch: string | null; body: Record<string, unknown> }[] = [];
    let current = conv({ tags: ['vip'] });
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [current] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(current)),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [message()], has_more: false })),
      http.put('*/api/v1/conversations/k1/priority', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        calls.push({ url: 'priority', ifMatch: request.headers.get('If-Match'), body });
        current = conv({ ...current, priority: body.priority, version: 4 });
        return HttpResponse.json(current);
      }),
      http.put('*/api/v1/conversations/k1/tags', async ({ request }) => {
        const body = (await request.json()) as { tags: string[] };
        calls.push({ url: 'tags', ifMatch: null, body });
        current = conv({ ...current, tags: body.tags });
        return HttpResponse.json(current);
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('combobox', { name: 'Prioridad' }));
    await user.click(await screen.findByRole('option', { name: 'Alta' }));
    await waitFor(() => expect(calls[0]).toBeDefined());
    expect(calls[0]).toMatchObject({ url: 'priority', ifMatch: '"3"', body: { priority: 'high' } });

    const add = screen.getByRole('combobox', { name: 'Añadir etiqueta' });
    await user.type(add, '  Facturación{Enter}');
    await waitFor(() => expect(calls[1]).toBeDefined());
    expect(calls[1]).toMatchObject({ url: 'tags', body: { tags: ['vip', 'facturación'] } });

    await user.click(await screen.findByRole('button', { name: 'Quitar la etiqueta vip' }));
    await waitFor(() => expect(calls[2]).toBeDefined());
    expect(calls[2]?.body).toEqual({ tags: ['facturación'] });
  });

  it('shows the reference, the start and the first reply in the information section', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv({ first_reply_at: '2026-12-10T10:30:00Z' }))),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
    );
    renderApp('/c/k1');
    const info = await screen.findByRole('region', { name: 'Información' });
    expect(within(info).getByText('#7')).toBeInTheDocument();
    expect(within(info).getByText('Referencia')).toBeInTheDocument();
    expect(within(info).queryByText('Todavía no')).not.toBeInTheDocument();
  });
});
