import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';

import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0043 §9 (part 2) in the panel: an admin creates a webhook, copies its secret, opens it,
// tests it, sees and resends its deliveries, and resumes a paused one.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const INBOX = {
  id: '0193a6a4-0000-7000-8000-0000000b0001',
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
    provider: 'webchat',
    status: 'active',
    config: {},
    credentials_set: true,
    connected_at: '2026-12-01T10:00:00Z',
  },
};
const now = new Date().toISOString();
const DELIVERY = {
  id: '0193a6a4-0000-7000-8000-0000000d0001',
  event: 'message.created',
  status: 'failed',
  attempts: 7,
  last_status_code: 500,
  last_duration_ms: 12,
  last_error: 'http_status',
  next_attempt_at: null,
  created_at: now,
  delivered_at: null,
  body: '{"event":"message.created"}',
};
const HOOK = {
  id: '0193a6a4-0000-7000-8000-0000000e0001',
  name: 'CRM',
  url: 'https://hooks.example.com/omni',
  events: ['message.created'],
  inbox_ids: [],
  status: 'paused',
  paused_at: now,
  rotated_until: null,
  version: 3,
  created_at: now,
  updated_at: now,
  last_delivery: DELIVERY,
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
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [INBOX] })),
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

describe('Webhooks tab (spec 0043 §9)', () => {
  it('creates a webhook for one inbox and shows its secret once', async () => {
    let hooks: Record<string, unknown>[] = [];
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.get('*/api/v1/webhooks', () => HttpResponse.json({ items: hooks })),
      http.post('*/api/v1/webhooks', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        if (String(sent.url).includes('127.0.0.1')) {
          return HttpResponse.json(
            { code: 'validation_failed', message: 'x', errors: [{ field: 'url', code: 'private_network' }] },
            { status: 422 },
          );
        }
        const w = { ...HOOK, ...sent, status: 'active', paused_at: null, last_delivery: null, version: 1 };
        hooks = [w];
        return HttpResponse.json({ webhook: w, secret: 'whsec_secretvalue' }, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/integrations?tab=webhooks');

    expect(await screen.findByText('Aún no hay webhooks')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Nuevo webhook' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Crear webhook' }));
    expect(await within(dialog).findByText('Escribe un nombre.')).toBeInTheDocument();
    expect(within(dialog).getByText('Escribe una dirección http o https completa.')).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText(/^Nombre/), 'Tienda');
    await user.type(within(dialog).getByLabelText(/^Dirección/), 'http://127.0.0.1:9000/x');
    await user.click(within(dialog).getByRole('button', { name: 'Crear webhook' }));
    expect(await within(dialog).findByText(/red privada/)).toBeInTheDocument();

    await user.clear(within(dialog).getByLabelText(/^Dirección/));
    await user.type(within(dialog).getByLabelText(/^Dirección/), 'https://tienda.example.com/hook');
    await user.click(within(dialog).getByLabelText('Contacto nuevo'));
    await user.click(await within(dialog).findByLabelText('Ventas'));
    await user.click(within(dialog).getByRole('button', { name: 'Crear webhook' }));

    expect(await within(dialog).findByText('Copia el secreto de firma')).toBeInTheDocument();
    expect(within(dialog).getByLabelText('Secreto de firma')).toHaveValue('whsec_secretvalue');
    expect(sent).toEqual({
      name: 'Tienda',
      url: 'https://tienda.example.com/hook',
      events: ['message.created', 'contact.created'],
      inbox_ids: [INBOX.id],
    });
    await user.click(within(dialog).getByRole('button', { name: 'Listo, lo guardé' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const row = (await screen.findByText('Tienda')).closest('tr') as HTMLElement;
    expect(within(row).getByText('Activo')).toBeInTheDocument();
    expect(screen.queryByText('whsec_secretvalue')).not.toBeInTheDocument();
  });

  it('opens a paused webhook, tests it, resends a delivery and resumes it', async () => {
    let hook: Record<string, unknown> = { ...HOOK };
    let redelivered = '';
    server.use(
      ...base(),
      http.get('*/api/v1/webhooks', () => HttpResponse.json({ items: [hook] })),
      http.get('*/api/v1/webhooks/:id/deliveries', () => HttpResponse.json({ items: [DELIVERY], next_cursor: null })),
      http.post('*/api/v1/webhooks/:id/test', () =>
        HttpResponse.json({
          ...DELIVERY,
          id: 'test',
          event: 'webhook.test',
          status: 'delivered',
          last_status_code: 200,
          last_error: null,
        }),
      ),
      http.post('*/api/v1/webhooks/:id/deliveries/:delivery/redeliver', ({ params }) => {
        redelivered = String(params.delivery);
        return HttpResponse.json({ ...DELIVERY, status: 'pending', attempts: 0 });
      }),
      http.post('*/api/v1/webhooks/:id/resume', () => {
        hook = { ...hook, status: 'active', paused_at: null };
        return HttpResponse.json(hook);
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/integrations?tab=webhooks');

    const row = (await screen.findByText('CRM')).closest('tr') as HTMLElement;
    expect(within(row).getByText('Pausado')).toBeInTheDocument();
    expect(within(row).getByText(/Fallida/)).toBeInTheDocument();
    await user.click(within(row).getByRole('button', { name: 'Abrir CRM' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/fallaron durante tres días seguidos/)).toBeInTheDocument();
    expect(await within(dialog).findByText(/Fallida · Código 500 · 12 ms/)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Probar' }));
    expect(await within(dialog).findByText('Prueba enviada: Entregada, Código 200.')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Reenviar' }));
    expect(await within(dialog).findByText('Entrega reenviada.')).toBeInTheDocument();
    expect(redelivered).toBe(DELIVERY.id);

    await user.click(within(dialog).getByRole('button', { name: 'Reanudar' }));
    expect(await within(dialog).findByText('Webhook reanudado.')).toBeInTheDocument();
    await waitFor(() => expect(within(dialog).queryByRole('button', { name: 'Reanudar' })).not.toBeInTheDocument());
  });
});
