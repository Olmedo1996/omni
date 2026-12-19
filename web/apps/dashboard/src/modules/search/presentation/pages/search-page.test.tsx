import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0032 in the panel: the overview, the highlight, a kind's page and a visible timeout.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const CONV = '0193a6a4-0000-7000-8000-0000000c0001';
const MESSAGE = {
  id: '0193a6a4-0000-7000-8000-00000000e001',
  conversation_id: CONV,
  conversation_number: 7,
  seq: 1,
  inbox_id: 'i1',
  conversation_status: 'open',
  contact_id: 'k1',
  contact_name: 'José Pérez',
  kind: 'message',
  sender_type: 'contact',
  sender_id: null,
  sender_label: '',
  created_at: '2026-12-19T10:00:00Z',
  attachment_name: '',
  snippet: { text: 'mi pedido es el 4412', cut_start: false, cut_end: false, ranges: [{ start: 3, end: 9 }] },
};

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
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('search (spec 0032)', () => {
  it('shows the first results of each kind with the words marked', async () => {
    let asked = '';
    server.use(
      ...base(),
      http.get('*/api/v1/search', ({ request }) => {
        asked = new URL(request.url).searchParams.get('q') ?? '';
        return HttpResponse.json({
          conversations: { items: [], next_cursor: null },
          messages: { items: [MESSAGE], next_cursor: 'c2' },
          contacts: { items: [], next_cursor: null, error: 'search_timeout' },
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/search');
    await user.type(await screen.findByRole('searchbox', { name: 'Texto de búsqueda' }), 'pedido');
    const messages = await screen.findByRole('region', { name: 'Mensajes' });
    expect(asked).toBe('pedido');
    const mark = within(messages).getByText('pedido', { selector: 'mark' });
    expect(mark).toBeInTheDocument();
    expect(within(messages).getByText(/Conversación #7 · José Pérez/)).toBeInTheDocument();
    expect(within(messages).getByRole('link')).toHaveAttribute('href', expect.stringContaining(`/c/${CONV}`));
    // The contacts that timed out say so; the messages still show.
    const contacts = screen.getByRole('region', { name: 'Contactos' });
    expect(within(contacts).getByRole('alert')).toHaveTextContent('La búsqueda tardó demasiado');
    await waitFor(() =>
      expect(JSON.parse(localStorage.getItem(`omni.search.recent.${ACME}`) ?? '[]')).toEqual(['pedido']),
    );
  });

  it('pages through a kind and shows a timeout as an error, never as nothing found', async () => {
    let calls = 0;
    server.use(
      ...base(),
      http.get('*/api/v1/search/messages', ({ request }) => {
        calls++;
        const cursor = new URL(request.url).searchParams.get('cursor');
        if (calls === 3) return HttpResponse.json({ code: 'search_timeout' }, { status: 503 });
        return HttpResponse.json(
          cursor
            ? { items: [{ ...MESSAGE, id: '0193a6a4-0000-7000-8000-00000000e002' }], next_cursor: null }
            : { items: [MESSAGE], next_cursor: 'c2' },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/search?q=pedido&tab=messages');
    expect(await screen.findByText(/Conversación #7/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Ver más' }));
    await waitFor(() => expect(screen.getAllByText(/Conversación #7/)).toHaveLength(2));
    await user.click(screen.getByRole('combobox', { name: 'Fechas' }));
    await user.click(await screen.findByRole('option', { name: 'Últimos 7 días' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('La búsqueda tardó demasiado');
    expect(screen.queryByText('No encontramos nada con estos filtros.')).not.toBeInTheDocument();
  });
});
