import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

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

const REASON = {
  id: '0193a6a4-0000-7000-8000-0000000a0009',
  model: 'conversation',
  key: 'motivo',
  name: 'Motivo',
  type: 'text',
  description: '',
  options: [],
  required_to_resolve: true,
  resolve_inbox_ids: [],
  version: 1,
  created_at: '2026-12-01T10:00:00Z',
};

describe('resolve with required attributes (spec 0053)', () => {
  it('asks for the empty attributes and resolves with them in the same step', async () => {
    const bodies: unknown[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv())),
      http.get('*/api/v1/attributes', () => HttpResponse.json({ items: [REASON] })),
      http.post('*/api/v1/conversations/k1/resolve', async ({ request }) => {
        const body = await request.json().catch(() => ({}));
        bodies.push(body);
        if (bodies.length === 1) {
          return HttpResponse.json(
            {
              type: 'about:blank',
              title: 'x',
              status: 422,
              code: 'required_attributes_missing',
              instance: '/x',
              request_id: 'r',
              errors: [{ field: 'motivo', code: 'required' }],
            },
            { status: 422, headers: { 'Content-Type': 'application/problem+json' } },
          );
        }
        return HttpResponse.json(conv({ status: 'resolved', version: 4, custom_attributes: { motivo: 'Resuelto' } }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    const row = await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });
    await user.pointer({ keys: '[MouseRight]', target: row });
    await user.click(await screen.findByRole('menuitem', { name: 'Resolver' }));

    const dialog = await screen.findByRole('dialog', { name: 'Completa para resolver' });
    const submit = within(dialog).getByRole('button', { name: 'Guardar y resolver' });
    expect(submit).toBeDisabled();
    await user.type(await within(dialog).findByRole('textbox', { name: 'Motivo' }), 'Resuelto');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    expect(within(dialog).getByText('Resuelto')).toBeInTheDocument();
    await user.click(submit);

    await waitFor(() => expect(bodies).toHaveLength(2));
    expect(bodies[1]).toEqual({ attributes: { motivo: 'Resuelto' } });
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Completa para resolver' })).not.toBeInTheDocument());
  });
});
