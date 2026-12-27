import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0031 in the panel: the list of rules, turning one on, creating and testing one.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const RULE = {
  id: 'r1',
  name: 'Facturas',
  description: '',
  event: 'message_received',
  conditions: { match: 'all', conditions: [{ field: 'message.text', op: 'contains_any', values: ['factura'] }] },
  actions: [{ type: 'add_tags', tags: ['facturacion'], team_id: null, user_id: null }],
  position: 1,
  stop_after_match: false,
  active: false,
  broken: false,
  last_acted_at: null,
  version: 1,
  updated_at: '2026-12-19T10:00:00Z',
};

function base() {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/automations', () => HttpResponse.json({ items: [RULE] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
    http.get('*/api/v1/flows', () =>
      HttpResponse.json({
        items: [FLOW, { ...FLOW, id: 'f2', name: 'Borrador', status: 'draft', published_version: 0, active_runs: 0 }],
      }),
    ),
  ];
}

const FLOW = {
  id: 'f1',
  name: 'Bienvenida',
  description: 'Menú de entrada',
  status: 'published',
  published_version: 3,
  active_runs: 2,
  version: 4,
  updated_at: '2026-12-27T10:00:00Z',
};

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('automations (spec 0031)', () => {
  it('lists the rules and turns one on', async () => {
    let active: unknown = null;
    server.use(
      ...base(),
      http.patch('*/api/v1/automations/r1/active', async ({ request }) => {
        active = await request.json();
        return HttpResponse.json({ ...RULE, active: true });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/automations');
    expect(await screen.findByText('Facturas')).toBeInTheDocument();
    expect(screen.getByText('Llega un mensaje del cliente')).toBeInTheDocument();
    await user.click(screen.getByRole('checkbox', { name: 'Activar Facturas' }));
    await waitFor(() => expect(active).toEqual({ active: true }));
  });

  it('tests a new rule without saving it, then saves it turned off', async () => {
    let tested: Record<string, unknown> | null = null;
    let created: Record<string, unknown> | null = null;
    server.use(
      ...base(),
      http.post('*/api/v1/automations/test', async ({ request }) => {
        tested = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({
          sample: 40,
          matched: 1,
          items: [{ conversation_id: 'c1', number: 7, contact_name: 'Beto' }],
        });
      }),
      http.post('*/api/v1/automations', async ({ request }) => {
        created = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...RULE, id: 'r2', name: 'Bajas' }, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/automations');
    await user.click(await screen.findByRole('button', { name: 'Nueva regla' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Nombre'), 'Bajas');
    await user.click(within(dialog).getByRole('button', { name: 'Probar' }));
    expect(await within(dialog).findByText(/se cumpliría en 1/)).toBeInTheDocument();
    expect(within(dialog).getByText(/Conversación #7/)).toBeInTheDocument();
    expect(tested).toMatchObject({ name: 'Bajas', event: 'message_received' });
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(created).toMatchObject({ name: 'Bajas', actions: [{ type: 'add_tags', tags: [] }] }));
    expect(await screen.findByText('Regla creada. Está desactivada: pruébala y actívala.')).toBeInTheDocument();
  });

  it('shows the wait of a rule that waits and saves it in minutes (spec 0052)', async () => {
    const waiting = {
      ...RULE,
      id: 'r3',
      name: 'Seguimiento',
      event: 'no_customer_reply',
      wait_minutes: 1440,
      conditions: { match: 'all', conditions: [] },
    };
    let saved: Record<string, unknown> | null = null;
    server.use(
      http.get('*/api/v1/automations', () => HttpResponse.json({ items: [waiting] })),
      http.get('*/api/v1/automations/r3', () => HttpResponse.json(waiting)),
      http.put('*/api/v1/automations/r3', async ({ request }) => {
        saved = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...waiting, wait_minutes: 2880, version: 2 });
      }),
      ...base(),
    );
    const user = userEvent.setup();
    renderApp('/settings/automations');
    expect(await screen.findByText('El cliente no responde durante…')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Editar Seguimiento' }));
    const dialog = await screen.findByRole('dialog');
    const wait = within(dialog).getByLabelText('Durante');
    expect(wait).toHaveValue(1);
    expect(within(dialog).getByRole('combobox', { name: 'Unidad' })).toHaveTextContent('Días');
    await user.clear(wait);
    await user.type(wait, '2');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toMatchObject({ event: 'no_customer_reply', wait_minutes: 2880 }));
  });

  it('lists the flows in their tab (spec 0063)', async () => {
    server.use(...base());
    const user = userEvent.setup();
    renderApp('/settings/automations');
    await user.click(await screen.findByRole('tab', { name: 'Flujos' }));
    const row = await screen.findByRole('row', { name: /Bienvenida/ });
    expect(within(row).getByText('Publicado v3')).toBeInTheDocument();
    expect(within(row).getByText('2 conversaciones')).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /Borrador/ })).toBeInTheDocument();
  });

  it('starts a published flow from a rule and keeps it apart from closing actions (spec 0063)', async () => {
    let created: Record<string, unknown> | null = null;
    server.use(
      ...base(),
      http.post('*/api/v1/automations', async ({ request }) => {
        created = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...RULE, id: 'r4', name: 'Menú' }, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/automations');
    await user.click(await screen.findByRole('button', { name: 'Nueva regla' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Nombre'), 'Menú');
    await user.click(within(dialog).getByRole('combobox', { name: '1. Acción' }));
    await user.click(await screen.findByRole('option', { name: 'Iniciar flujo' }));
    await user.click(within(dialog).getByRole('combobox', { name: 'Flujo' }));
    expect(screen.queryByRole('option', { name: 'Borrador' })).not.toBeInTheDocument();
    await user.click(await screen.findByRole('option', { name: 'Bienvenida' }));
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(created).toMatchObject({ actions: [{ type: 'start_flow', flow_id: 'f1' }] }));
  });
});
