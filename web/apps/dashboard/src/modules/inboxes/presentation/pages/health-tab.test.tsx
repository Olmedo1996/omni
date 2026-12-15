import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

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

const inbox = (access: 'admin' | 'member', health = 'problem', version = 1) => ({
  id: 'i1',
  name: 'Soporte',
  reply_policy: 'open',
  reopen_window_days: 7,
  sender_name_style: 'friendly',
  business_name: null,
  version,
  archived: false,
  member_count: 1,
  my_access: access,
  created_at: '2026-12-01T10:00:00Z',
  health_state: health,
  connection: {
    provider: 'telegram',
    status: 'active',
    external_id: '7100000001',
    webhook_url: 'https://omni.example/webhooks/telegram/t1',
  },
});

const problem = {
  state: 'problem',
  active: true,
  checking: false,
  reasons: [
    { code: 'webhook_moved', since: '2026-12-14T10:00:00Z' },
    { code: 'some_future_code', since: '2026-12-14T10:00:00Z' },
  ],
  checked_at: '2026-12-14T10:00:00Z',
  next_check_at: '2026-12-14T16:00:00Z',
  provider: { webhook: 'other', pending_updates: '3', bot_username: 'acme_bot' },
  receipts: { failed: 2, stale_pending: 0, last_received_at: '2026-12-14T09:00:00Z' },
};

function as(role: 'admin' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/providers', () =>
      HttpResponse.json({
        items: [
          {
            key: 'telegram',
            fields: [],
            capabilities: {
              reply_window_hours: 0,
              templates: false,
              webhook_verification: false,
              max_text_length: 4096,
              webhook_registration: true,
            },
          },
        ],
      }),
    ),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('connection health', () => {
  it('warns an agent with a banner and offers no health tab', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox('member'))),
    );
    renderApp('/settings/inboxes/i1');
    expect(await screen.findByText(/Avisa a un administrador/)).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Salud' })).not.toBeInTheDocument();
  });

  it('shows the state, the known reasons and what the channel said, and checks now', async () => {
    let checks = 0;
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox('admin'))),
      http.get('*/api/v1/inboxes/i1/health', () => HttpResponse.json(problem)),
      http.post('*/api/v1/inboxes/i1/health/check', () => {
        checks++;
        if (checks > 1) {
          return HttpResponse.json(
            { status: 429, code: 'check_too_soon', title: 'too soon' },
            { status: 429, headers: { 'Retry-After': '42' } },
          );
        }
        return new HttpResponse(null, { status: 202 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/inboxes/i1');
    expect(await screen.findByText(/Revisa la pestaña Salud/)).toBeInTheDocument();
    await user.click(await screen.findByRole('tab', { name: 'Salud' }));

    expect(await screen.findByText('Con problemas')).toBeInTheDocument();
    expect(screen.getByText(/ya no apunta a Omni/)).toBeInTheDocument();
    // An unknown code is left out, never shown raw.
    expect(screen.queryByText(/some_future_code/)).not.toBeInTheDocument();
    expect(screen.getByText('Apunta a otro sitio')).toBeInTheDocument();
    expect(screen.getByText('acme_bot')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Comprobar ahora' }));
    expect(await screen.findByText(/Comprobación en marcha/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Comprobar ahora' }));
    expect(await screen.findByText(/Vuelve a intentarlo en 42 s/)).toBeInTheDocument();
  });

  it('saves the silence alert with the inbox version and rejects an invalid number', async () => {
    const sent: unknown[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox('admin', 'ok', 3))),
      http.get('*/api/v1/inboxes/i1/health', () =>
        HttpResponse.json({ ...problem, state: 'ok', reasons: [], provider: {} }),
      ),
      http.patch('*/api/v1/inboxes/i1', async ({ request }) => {
        sent.push(await request.json());
        return HttpResponse.json({ ...inbox('admin', 'ok', 4), silence_alert_hours: 12 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/inboxes/i1');
    await user.click(await screen.findByRole('tab', { name: 'Salud' }));
    const field = await screen.findByLabelText('Horas sin mensajes');
    await user.clear(field);
    await user.type(field, '500');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText(/número entero de 0 a 168/)).toBeInTheDocument();
    expect(sent).toHaveLength(0);

    await user.clear(field);
    await user.type(field, '12');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Guardado.')).toBeInTheDocument();
    expect(sent).toEqual([expect.objectContaining({ version: 3, silence_alert_hours: 12 })]);
  });

  it('changes the webhook URL after confirming', async () => {
    let rotated = 0;
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox('admin', 'ok'))),
      http.get('*/api/v1/inboxes/i1/health', () =>
        HttpResponse.json({ ...problem, state: 'ok', reasons: [], provider: {} }),
      ),
      http.post('*/api/v1/inboxes/i1/connection/webhook-token/rotate', () => {
        rotated++;
        return HttpResponse.json({
          webhook_url: 'https://omni.example/webhooks/telegram/t2',
          previous_valid_until: '2026-12-15T10:00:00Z',
          webhook_registration: { state: 'registered', at: '2026-12-14T10:00:00Z' },
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/inboxes/i1');
    await user.click(await screen.findByRole('tab', { name: 'Conexión' }));
    expect(await screen.findByText(/Omni registra la nueva en el canal por ti/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cambiar URL' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Sí, cambiar' }));
    expect(await screen.findByText(/URL cambiada/)).toBeInTheDocument();
    expect(rotated).toBe(1);
  });

  it('shows a dot with the state in words in the list', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [inbox('admin', 'warning')] })),
    );
    renderApp('/settings/inboxes');
    const row = (await screen.findByRole('link', { name: /Soporte/ })).closest('tr');
    expect(row).not.toBeNull();
    expect(within(row as HTMLElement).getByText('Con avisos')).toBeInTheDocument();
  });
});
