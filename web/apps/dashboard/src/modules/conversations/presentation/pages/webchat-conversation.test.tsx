import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0028: a web chat conversation says whether the visitor has the chat open and where they
// wrote from, and tells the visitor when the person writes a reply (never a note).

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
  assignee_id: ME.id,
  last_seq: 1,
  unread: false,
  version: 3,
  last_activity_at: '2026-12-10T10:00:00Z',
  created_at: '2026-12-10T09:00:00Z',
  channel: { templates: false, typing: true, max_text_length: 5000 },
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
  content_type: 'text',
  created_at: '2026-12-10T10:00:00Z',
  ...over,
});
const contact = {
  id: 'p1',
  name: 'Beto Ruiz',
  email: null,
  phone: '+5491100000000',
  blocked: false,
  deleted: false,
  erased: false,
  version: 1,
  identities: [],
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
};
function base(c: Record<string, unknown>, messages = [message()]) {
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
      HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
    http.get('*/api/v1/conversations/k1', () => HttpResponse.json(c)),
    http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: messages, has_more: false })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const visitor = (over: Record<string, unknown> = {}) => ({
  online: false,
  page_url: 'https://shop.example.com/pricing',
  browser: 'Firefox, Windows',
  ...over,
});

function sending(sent: Record<string, unknown>[], typing: boolean[]) {
  return [
    http.post('*/api/v1/conversations/k1/typing', async ({ request }) => {
      typing.push(((await request.json()) as { typing: boolean }).typing);
      return new HttpResponse(null, { status: 204 });
    }),
    http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
      const b = (await request.json()) as Record<string, unknown>;
      sent.push(b);
      return HttpResponse.json(
        message({ id: 'm2', seq: 2, direction: 'outgoing', sender_type: 'user', sender_id: ME.id, body: b.body }),
        { status: 201 },
      );
    }),
  ];
}

describe('web chat conversation (spec 0028)', () => {
  it('says the visitor does not have the chat open, and where they wrote from', async () => {
    server.use(...base(conv({ visitor: visitor() })));
    renderApp('/c/k1');
    expect(await screen.findByText(/El visitante no tiene el chat abierto/)).toBeInTheDocument();
    const info = screen.getByRole('region', { name: 'Información' });
    expect(within(info).getByText('https://shop.example.com/pricing')).toBeInTheDocument();
    expect(within(info).getByText('Firefox, Windows')).toBeInTheDocument();
  });

  it('says nothing while the visitor is connected', async () => {
    server.use(...base(conv({ visitor: visitor({ online: true }) })));
    renderApp('/c/k1');
    await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    expect(screen.queryByText(/El visitante no tiene el chat abierto/)).not.toBeInTheDocument();
  });

  it('tells the visitor while the person writes a reply, and stops on send', async () => {
    const sent: Record<string, unknown>[] = [];
    const typing: boolean[] = [];
    server.use(...base(conv({ visitor: visitor({ online: true }) })), ...sending(sent, typing));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, 'Hola');
    await waitFor(() => expect(typing).toEqual([true]), { timeout: 2000 });
    await user.keyboard('{Control>}{Enter}{/Control}');
    await waitFor(() => expect(sent).toHaveLength(1));
    await waitFor(() => expect(typing).toEqual([true, false]));
  });

  it('never tells the visitor about a note', async () => {
    const typing: boolean[] = [];
    server.use(...base(conv({ visitor: visitor({ online: true }) })), ...sending([], typing));
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('button', { name: 'Nota' }));
    await user.type(screen.getByRole('textbox', { name: 'Escribe tu respuesta' }), 'solo para el equipo');
    await new Promise((r) => setTimeout(r, 100));
    expect(typing).toEqual([]);
  });

  it('does not send typing on other channels', async () => {
    const typing: boolean[] = [];
    server.use(...base(conv({ channel: { templates: false } })), ...sending([], typing));
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.type(await screen.findByRole('textbox', { name: 'Escribe tu respuesta' }), 'Hola');
    await new Promise((r) => setTimeout(r, 100));
    expect(typing).toEqual([]);
    expect(screen.queryByText(/El visitante/)).not.toBeInTheDocument();
  });
});
