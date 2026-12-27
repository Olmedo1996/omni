import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0059 §9 in the panel: an admin writes a campaign in three steps, sees its reach, schedules
// it and reads its report; the words of the company are saved in Settings.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const INBOX = '0193a6a4-0000-7000-8000-0000000b0001';
const CAMPAIGN = '0193a6a4-0000-7000-8000-0000000ca001';

const inbox = {
  id: INBOX,
  name: 'WhatsApp Ventas',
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
    provider: 'whatsapp',
    status: 'active',
    external_id: '100000000000001',
    config: {},
    credentials_set: true,
    connected_at: '2026-12-01T10:00:00Z',
    disconnected_at: null,
    webhook_url: 'https://app.example.com/webhooks/whatsapp/T',
  },
};

const campaign = (over: Record<string, unknown> = {}) => ({
  id: CAMPAIGN,
  name: 'Pedidos listos',
  inbox_id: INBOX,
  template_name: 'order_ready',
  template_language: 'es',
  variables: { '1': { field: 'first_name' }, '2': { text: 'A-1' } },
  audience_filter: '{"conditions":[]}',
  consent_mode: 'granted',
  rate_per_minute: 60,
  status: 'draft',
  scheduled_at: null,
  started_at: null,
  finished_at: null,
  pause_reason: null,
  failures_in_row: 0,
  created_by: ME.id,
  version: 1,
  created_at: '2027-01-10T10:00:00Z',
  updated_at: '2027-01-10T10:00:00Z',
  ...over,
});

const report = (c: Record<string, unknown>, over: Record<string, unknown> = {}) => ({
  campaign: c,
  total: 0,
  pending: 0,
  sending: 0,
  sent: 0,
  failed: 0,
  skipped: 0,
  delivered: 0,
  read: 0,
  replied: 0,
  reasons: {},
  ...over,
});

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
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [inbox] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/views', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/custom-attributes', () => HttpResponse.json({ items: [] })),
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

describe('Campaigns (spec 0059 §9)', () => {
  it('writes a draft in three steps with its reach and the template filled in', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.get('*/api/v1/campaigns', () => HttpResponse.json({ items: [] })),
      http.get(`*/api/v1/inboxes/${INBOX}/templates`, () =>
        HttpResponse.json({
          items: [
            {
              name: 'order_ready',
              language: 'es',
              category: 'UTILITY',
              body: 'Hola {{1}}, tu pedido {{2}} está listo.',
              variables: ['1', '2'],
            },
          ],
        }),
      ),
      http.post('*/api/v1/campaigns/audience-preview', () =>
        HttpResponse.json({ total: 5, blocked: 0, no_phone: 1, granted: 2, unknown: 1, revoked: 1, receivers: 2 }),
      ),
      http.post('*/api/v1/campaigns', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(campaign(), { status: 201 });
      }),
      http.get(`*/api/v1/campaigns/${CAMPAIGN}/report`, () => HttpResponse.json(report(campaign()))),
    );
    const user = userEvent.setup();
    renderApp('/campaigns');
    expect(await screen.findByText('Aún no hay campañas')).toBeInTheDocument();
    await user.click(screen.getAllByRole('link', { name: 'Nueva campaña' })[0] as HTMLElement);

    await user.type(await screen.findByLabelText('Nombre de la campaña'), 'Pedidos listos');
    // The only WhatsApp inbox is chosen; its templates come.
    await user.click(await screen.findByRole('combobox', { name: 'Plantilla' }));
    await user.click(await screen.findByRole('option', { name: 'order_ready · es' }));
    await user.click(screen.getByRole('combobox', { name: 'Valor de 2' }));
    await user.click(await screen.findByRole('option', { name: 'Texto fijo' }));
    await user.type(screen.getByLabelText('Texto de 2'), 'A-1');
    expect(screen.getByText('Hola [Nombre (primera palabra)], tu pedido A-1 está listo.')).toBeInTheDocument();
    expect(await screen.findByText('2 la recibirán')).toBeInTheDocument();
    expect(screen.getByText('1 se dieron de baja')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Guardar borrador' }));
    expect(await screen.findByRole('heading', { name: 'Pedidos listos' })).toBeInTheDocument();
    expect(sent).toMatchObject({
      name: 'Pedidos listos',
      inbox_id: INBOX,
      template_name: 'order_ready',
      variables: { '1': { field: 'first_name' }, '2': { text: 'A-1' } },
      consent_mode: 'granted',
    });
  });

  it('schedules a draft now and shows the results with the reasons', async () => {
    let status = campaign();
    let change: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.get(`*/api/v1/campaigns/${CAMPAIGN}/report`, () =>
        HttpResponse.json(
          status.status === 'draft'
            ? report(status)
            : report(status, {
                total: 4,
                sent: 2,
                delivered: 2,
                read: 1,
                replied: 1,
                skipped: 2,
                reasons: { revoked: 2 },
              }),
        ),
      ),
      http.post(`*/api/v1/campaigns/${CAMPAIGN}/status`, async ({ request }) => {
        change = (await request.json()) as Record<string, unknown>;
        status = campaign({
          status: 'completed',
          version: 2,
          started_at: '2027-01-10T11:00:00Z',
          finished_at: '2027-01-10T11:05:00Z',
        });
        return HttpResponse.json(status);
      }),
      http.get(`*/api/v1/campaigns/${CAMPAIGN}/recipients`, () =>
        HttpResponse.json({
          items: [
            {
              id: 'r1',
              contact_id: 'k1',
              contact_name: 'Ana Pérez',
              status: 'sent',
              reason: null,
              conversation_id: 'v1',
              sent_at: '2027-01-10T11:01:00Z',
              delivery: 'read',
              replied: true,
            },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp(`/campaigns/${CAMPAIGN}`);
    await user.click(await screen.findByRole('button', { name: 'Programar' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Empezar a enviar' }));
    expect(change).toMatchObject({ action: 'schedule', version: 1, scheduled_at: null });

    expect(await screen.findByText('Terminada')).toBeInTheDocument();
    expect(await screen.findByText('Se dieron de baja')).toBeInTheDocument();
    const table = await screen.findByRole('table', { name: 'Destinatarios' });
    expect(within(table).getByText('Ana Pérez')).toBeInTheDocument();
    expect(within(table).getByText('Respondió')).toBeInTheDocument();
  });

  it('saves the opt-out words of the company', async () => {
    let saved: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.get('*/api/v1/tenant/marketing', () =>
        HttpResponse.json({
          opt_out_words: ['BAJA', 'STOP'],
          opt_out_reply: '',
          opt_in_words: ['ALTA'],
          opt_in_reply: '',
          version: 0,
        }),
      ),
      http.put('*/api/v1/tenant/marketing', async ({ request }) => {
        saved = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...saved, opt_out_words: ['BAJA', 'STOP', 'CHAU'], version: 1 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/consent');
    const words = await screen.findByLabelText('Palabras de baja');
    expect(words).toHaveValue('BAJA, STOP');
    await user.clear(words);
    await user.type(words, 'BAJA, STOP, chau');
    await user.type(screen.getByLabelText('Respuesta a una baja'), 'Listo, no te escribimos más.');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Guardamos las palabras.')).toBeInTheDocument();
    expect(saved).toMatchObject({
      opt_out_words: ['BAJA', 'STOP', 'chau'],
      opt_out_reply: 'Listo, no te escribimos más.',
      version: 0,
    });
  });
});
