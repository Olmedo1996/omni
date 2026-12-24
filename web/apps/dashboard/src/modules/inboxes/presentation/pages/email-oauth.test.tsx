import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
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
const field = (key: string, kind = 'config', generated = false) => ({ key, kind, required: false, generated });
const EMAIL = {
  key: 'email',
  capabilities: { email: true },
  fields: [
    field('address'),
    field('imap_host'),
    field('imap_port'),
    field('imap_security'),
    field('imap_username'),
    field('imap_password', 'secret'),
    field('smtp_host'),
    field('smtp_port'),
    field('smtp_security'),
    field('smtp_username'),
    field('smtp_password', 'secret'),
    field('import_days'),
    field('auth', 'config', true),
    field('oauth_refresh_token', 'secret', true),
  ],
};
const INBOX = {
  id: 'mb1',
  name: 'soporte@empresa.test',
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
    provider: 'email',
    status: 'active',
    external_id: 'soporte@empresa.test',
    config: { address: 'soporte@empresa.test', auth: 'google', imap_host: 'imap.gmail.com' },
    credentials_set: true,
    credentials_state: 'invalid',
  },
};

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function base() {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/providers', () => HttpResponse.json({ items: [EMAIL] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/email-oauth/providers', () => HttpResponse.json({ providers: ['google', 'microsoft'] })),
    http.get('*/api/v1/inboxes/mb1', () => HttpResponse.json(INBOX)),
    http.get('*/api/v1/inboxes/mb1/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes/mb1/health', () =>
      HttpResponse.json({ state: 'ok', reasons: [], checked_at: null, next_check_at: null }),
    ),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
  ];
}

describe('mailboxes connected with Google or Microsoft (spec 0044)', () => {
  it('offers the providers on the mailbox step and starts the sign-in', async () => {
    const starts: unknown[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/email-oauth/:provider/start', async ({ request, params }) => {
        starts.push({ provider: params.provider, body: await request.json() });
        return HttpResponse.json({ url: 'https://accounts.example.test/authorize' });
      }),
    );
    renderApp('/settings/inboxes/new?channel=email&oauth_error=already_connected');
    expect(
      await screen.findByText('Esa dirección ya tiene una bandeja. Ábrela y usa Volver a conectar.'),
    ).toBeVisible();
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Conectar con Google' }));
    expect(screen.getByRole('button', { name: 'Conectar con Microsoft' })).toBeInTheDocument();
    await waitFor(() => expect(starts).toEqual([{ provider: 'google', body: {} }]));
  });

  it('reconnects an OAuth mailbox by signing in again, with no password form', async () => {
    const starts: unknown[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/email-oauth/:provider/start', async ({ request, params }) => {
        starts.push({ provider: params.provider, body: await request.json() });
        return HttpResponse.json({ url: 'https://accounts.example.test/authorize' });
      }),
    );
    renderApp('/settings/inboxes/mb1?oauth_error=other_account');
    expect(
      await screen.findByText('Iniciaste sesión con otra cuenta. Usa la misma dirección de esta bandeja.'),
    ).toBeVisible();
    expect(await screen.findByText('Conectada con Google')).toBeVisible();
    expect(screen.queryByText('Actualizar credenciales')).not.toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Volver a conectar con Google' }));
    await waitFor(() => expect(starts).toEqual([{ provider: 'google', body: { inbox_id: 'mb1' } }]));
  });
});
