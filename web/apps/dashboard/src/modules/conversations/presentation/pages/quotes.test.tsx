import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0055 part 1: «Responder» on a message puts it over the editor and the reply carries it;
// a quote shows on top of the message, and one omni does not have says so.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana Gómez',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const BRUNO = '0193a6a4-0000-7000-8000-000000000002';
const CARLA = '0193a6a4-0000-7000-8000-000000000003';
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const conv = {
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
};
const person = (id: string, name: string, role: string) => ({
  user_id: id,
  display_name: name,
  email: `${name.split(' ')[0]?.toLowerCase()}@example.com`,
  role,
  joined_at: '2026-12-01T10:00:00Z',
});
const incoming = {
  id: 'm1',
  conversation_id: 'k1',
  seq: 1,
  direction: 'incoming',
  kind: 'message',
  body: '¿Tienen el talle M en azul?',
  sender_type: 'contact',
  sender_id: 'p1',
  delivery_status: 'none',
  created_at: '2026-12-10T10:00:00Z',
};
const quoting = {
  ...incoming,
  id: 'm2',
  seq: 2,
  body: 'y en rojo',
  reply_to: {
    available: true,
    message_id: 'm1',
    sender_type: 'contact',
    direction: 'incoming',
    excerpt: '¿Tienen el talle M en azul?',
  },
};
const lost = { ...incoming, id: 'm3', seq: 3, body: 'esto también', reply_to: { available: false } };

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function handlers(sent: Record<string, unknown>[], channel: Record<string, unknown>) {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/contacts/p1', () => HttpResponse.json({}, { status: 404 })),
    http.get('*/api/v1/inboxes/i1', () => HttpResponse.json({}, { status: 404 })),
    http.get('*/api/v1/inboxes/i1/members', () =>
      HttpResponse.json({ items: [person(ME.id, ME.display_name, 'agent')] }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [person(ME.id, ME.display_name, 'agent')] })),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/replies', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/macros', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv] })),
    http.get('*/api/v1/conversations/k1', () => HttpResponse.json({ ...conv, channel })),
    http.get('*/api/v1/conversations/k1/messages', () =>
      HttpResponse.json({ items: [lost, quoting, incoming], has_more: false }),
    ),
    http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
      sent.push((await request.json()) as Record<string, unknown>);
      return HttpResponse.json({}, { status: 500 });
    }),
  ];
}

describe('quotes (spec 0055)', () => {
  it('shows the quotes of the contact and answers a message', async () => {
    const sent: Record<string, unknown>[] = [];
    server.use(...handlers(sent, { templates: false, quote: true }));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    expect(await within(log).findByRole('button', { name: 'Ir al mensaje citado de Contacto' })).toBeInTheDocument();
    expect(within(log).getByText('Mensaje no disponible')).toBeInTheDocument();

    const first = within(log).getAllByText('¿Tienen el talle M en azul?')[0] as HTMLElement;
    const row = first.closest('.group\\/msg') as HTMLElement;
    await user.click(within(row).getByRole('button', { name: 'Responder' }));
    expect(screen.getByText('Respondiendo a Contacto')).toBeInTheDocument();
    const box = screen.getByRole('textbox', { name: 'Escribe tu respuesta' });
    expect(box).toHaveFocus();
    await user.type(box, 'Sí, hay');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]).toMatchObject({ kind: 'message', body: 'Sí, hay', reply_to_message_id: 'm1' });
  });

  it('says when the channel does not show quotes, and the quote can be taken away', async () => {
    const sent: Record<string, unknown>[] = [];
    server.use(...handlers(sent, { templates: false }));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    const row = (await within(log).findByText('esto también')).closest('.group\\/msg') as HTMLElement;
    await user.click(within(row).getByRole('button', { name: 'Responder' }));
    expect(screen.getByText('Este canal no muestra citas: el cliente recibe solo el texto.')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(screen.queryByText('Respondiendo a Contacto')).not.toBeInTheDocument();
    await user.type(screen.getByRole('textbox', { name: 'Escribe tu respuesta' }), 'Hola');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]).not.toHaveProperty('reply_to_message_id');
  });
});
