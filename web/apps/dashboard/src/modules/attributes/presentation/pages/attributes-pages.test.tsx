import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { renderApp } from '@/test/render-app';

// Spec 0038 in the panel: an admin defines attributes, a value is set in place on a contact, and
// the contacts list takes a filter from the address and saves it as a view.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const PLAN = {
  id: '0193a6a4-0000-7000-8000-0000000a0001',
  model: 'contact',
  key: 'plan',
  name: 'Plan',
  type: 'list',
  description: '',
  options: [
    { id: 'o1', label: 'Básico' },
    { id: 'o2', label: 'Pro' },
  ],
  version: 1,
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
};
const ORDER = {
  ...PLAN,
  id: '0193a6a4-0000-7000-8000-0000000a0002',
  key: 'order',
  name: 'Pedido',
  type: 'text',
  options: [],
};
const contact = (over: Record<string, unknown> = {}) => ({
  id: 'c1',
  name: 'Ana López',
  email: 'ana@example.com',
  phone: null,
  blocked: false,
  deleted: false,
  erased: false,
  version: 3,
  identities: [],
  custom_attributes: { plan: 'o2' },
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
  ...over,
});
const empty = { items: [], next_cursor: null };

function base(definitions: unknown[] = [PLAN, ORDER]) {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
    http.get('*/api/v1/views', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/attributes', ({ request }) => {
      const model = new URL(request.url).searchParams.get('model');
      return HttpResponse.json({ items: definitions.filter((d) => (d as { model: string }).model === model) });
    }),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('attributes settings (spec 0038 §9)', () => {
  it('creates an attribute with the key proposed from its name', async () => {
    let sent: unknown;
    server.use(
      ...base(),
      http.post('*/api/v1/attributes', async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(
          { ...ORDER, id: 'new', key: 'numero_pedido', name: 'Número de pedido' },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/attributes');
    expect(await screen.findByText('Plan')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Nuevo atributo' }));
    const panel = await screen.findByRole('dialog');
    await user.type(within(panel).getByLabelText('Nombre visible'), 'Número de pedido');
    expect(within(panel).getByLabelText('Clave')).toHaveValue('numero_pedido');
    await user.click(within(panel).getByRole('button', { name: 'Crear atributo' }));
    expect(await screen.findByText('Atributo creado.')).toBeInTheDocument();
    expect(sent).toEqual({
      model: 'contact',
      key: 'numero_pedido',
      name: 'Número de pedido',
      type: 'text',
      description: '',
    });
  });

  it('marks a conversation attribute as required to resolve in one inbox (spec 0053)', async () => {
    let sent: unknown;
    server.use(
      http.get('*/api/v1/inboxes', () =>
        HttpResponse.json({
          items: [
            {
              id: '0193a6a4-0000-7000-8000-0000000b0001',
              name: 'Soporte',
              reply_policy: 'open',
              reopen_window_days: 7,
              sender_name_style: 'friendly',
              business_name: null,
              version: 1,
              archived: false,
              member_count: 1,
              my_access: 'admin',
              created_at: '2026-12-01T10:00:00Z',
              connection: {
                provider: 'telegram',
                status: 'active',
                external_id: '7100000001',
                webhook_url: 'https://omni.example/webhooks/telegram/t1',
              },
            },
            {
              id: '0193a6a4-0000-7000-8000-0000000b0002',
              name: 'Ventas',
              reply_policy: 'open',
              reopen_window_days: 7,
              sender_name_style: 'friendly',
              business_name: null,
              version: 1,
              archived: false,
              member_count: 1,
              my_access: 'admin',
              created_at: '2026-12-01T10:00:00Z',
              connection: {
                provider: 'telegram',
                status: 'active',
                external_id: '7100000001',
                webhook_url: 'https://omni.example/webhooks/telegram/t1',
              },
            },
          ],
        }),
      ),
      ...base(),
      http.post('*/api/v1/attributes', async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(
          { ...ORDER, id: 'new', model: 'conversation', key: 'motivo', name: 'Motivo', required_to_resolve: true },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/attributes');
    await user.click(await screen.findByRole('tab', { name: 'Conversaciones' }));
    await user.click(screen.getByRole('button', { name: 'Nuevo atributo' }));
    const panel = await screen.findByRole('dialog');
    await user.type(within(panel).getByLabelText('Nombre visible'), 'Motivo');
    await user.click(within(panel).getByLabelText('Obligatorio para resolver'));
    await user.click(await within(panel).findByLabelText('Ventas'));
    await user.click(within(panel).getByRole('button', { name: 'Crear atributo' }));
    expect(await screen.findByText('Atributo creado.')).toBeInTheDocument();
    expect(sent).toEqual({
      model: 'conversation',
      key: 'motivo',
      name: 'Motivo',
      type: 'text',
      description: '',
      required_to_resolve: true,
      resolve_inbox_ids: ['0193a6a4-0000-7000-8000-0000000b0002'],
    });
  });

  it('says how many values a delete removes before it deletes', async () => {
    let deleted = '';
    server.use(
      ...base(),
      http.get('*/api/v1/attributes/:id/usage', () => HttpResponse.json({ count: 3 })),
      http.delete('*/api/v1/attributes/:id', ({ params }) => {
        deleted = String(params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/attributes');
    await user.click(await screen.findByRole('button', { name: 'Borrar Plan' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(await within(dialog).findByText(/Se borran sus valores en 3 registros/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Sí, borrar' }));
    await waitFor(() => expect(deleted).toBe(PLAN.id));
  });
});

describe('values on a contact', () => {
  it('shows the values and saves an empty one in place', async () => {
    let sent: unknown;
    server.use(
      ...base(),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
      http.get('*/api/v1/contacts/c1/notes', () => HttpResponse.json(empty)),
      http.get('*/api/v1/contacts/c1/history', () => HttpResponse.json(empty)),
      http.get('*/api/v1/contacts/c1/merges', () => HttpResponse.json({ items: [] })),
      http.patch('*/api/v1/contacts/c1/attributes', async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(contact({ custom_attributes: { plan: 'o2', order: 'A-1' } }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    expect(await screen.findByText('Atributos del contacto')).toBeInTheDocument();
    expect(await screen.findByText('Pro')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Agregar Pedido' }));
    const input = screen.getByRole('textbox', { name: 'Pedido' });
    await user.type(input, 'A-1');
    const form = input.closest('form');
    if (!form) throw new Error('no form');
    await user.click(within(form).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(sent).toEqual({ set: { order: 'A-1' }, unset: [] }));
  });
});

describe('contacts filter and views (spec 0038 §4)', () => {
  it('sends the filter of the address, shows it as a chip and saves it as a view', async () => {
    const filter = JSON.stringify({ conditions: [{ field: 'attr.plan', op: 'is', values: ['o2'] }] });
    const asked: (string | null)[] = [];
    let saved: unknown;
    server.use(
      ...base(),
      http.get('*/api/v1/contacts', ({ request }) => {
        asked.push(new URL(request.url).searchParams.get('filter'));
        return HttpResponse.json({ items: [contact()], next_cursor: null });
      }),
      http.post('*/api/v1/views', async ({ request }) => {
        saved = await request.json();
        return HttpResponse.json(
          {
            id: '0193a6a4-0000-7000-8000-0000000b0001',
            type: 'contact',
            name: 'Clientes Pro',
            filter: JSON.parse(filter),
            shared: false,
            created_at: '2026-12-01T10:00:00Z',
            updated_at: '2026-12-01T10:00:00Z',
          },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp(`/contacts?filter=${encodeURIComponent(filter)}`);
    await waitFor(() => expect(asked).toContain(filter));
    const chips = await screen.findByRole('list', { name: 'Filtros aplicados' });
    expect(await within(chips).findByText('Plan es Pro')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Guardar vista' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Nombre'), 'Clientes Pro');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() =>
      expect(saved).toEqual({ type: 'contact', name: 'Clientes Pro', filter: JSON.parse(filter), shared: false }),
    );
  });
});
