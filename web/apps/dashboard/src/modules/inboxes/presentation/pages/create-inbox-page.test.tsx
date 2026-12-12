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
const EVA = {
  user_id: '0193a6a4-0000-7000-8000-0000000000e1',
  display_name: 'Eva',
  email: 'eva@example.com',
  role: 'agent' as const,
  joined_at: '2026-12-02T10:00:00Z',
};
const PROVIDERS = {
  items: [
    {
      key: 'dev_fake',
      fields: [
        { key: 'account', kind: 'config', required: true },
        { key: 'token', kind: 'secret', required: true },
      ],
    },
  ],
};
const CREATED = {
  id: 'new1',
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
    provider: 'dev_fake',
    status: 'active',
    external_id: 'acct-1',
    config: { account: 'acct-1' },
    credentials_set: true,
  },
};

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r', ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

function base() {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/providers', () => HttpResponse.json(PROVIDERS)),
    http.get('*/api/v1/tenant/members', () =>
      HttpResponse.json({ items: [{ ...EVA, user_id: ME.id, display_name: 'Ana', role: 'admin' }, EVA] }),
    ),
    http.get('*/api/v1/inboxes/new1', () => HttpResponse.json(CREATED)),
    http.get('*/api/v1/inboxes/new1/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
  ];
}

async function toAccountStep(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByLabelText('Canal de prueba'));
  await user.click(screen.getByRole('button', { name: 'Siguiente' }));
}

async function fillAccount(user: ReturnType<typeof userEvent.setup>, token: string) {
  const account = await screen.findByLabelText('Cuenta');
  await user.clear(account);
  await user.type(account, 'acct-1');
  await user.type(screen.getByLabelText('Token'), token);
  await user.click(screen.getByRole('button', { name: 'Siguiente' }));
}

describe('/settings/inboxes/new', () => {
  it('creates an inbox in four steps and opens it, sending the secret once', async () => {
    const bodies: unknown[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/inboxes', async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(CREATED, { status: 201 });
      }),
    );
    const { router } = renderApp('/settings/inboxes/new');
    const user = userEvent.setup();
    await toAccountStep(user);
    expect(screen.getByLabelText('Token')).toHaveAttribute('type', 'password');
    await fillAccount(user, 'secret-value');

    const name = await screen.findByLabelText('Nombre');
    await user.type(name, '  Ventas ');
    expect(screen.getByText(/0 = una conversación nueva cada vez/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));

    await user.click(await screen.findByRole('checkbox', { name: /Eva/ }));
    await user.click(screen.getByRole('button', { name: 'Crear bandeja' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/settings/inboxes/new1'));
    expect(bodies).toEqual([
      expect.objectContaining({
        provider: 'dev_fake',
        name: 'Ventas',
        config: { account: 'acct-1' },
        credentials: { token: 'secret-value' },
        member_ids: [EVA.user_id],
      }),
    ]);
  });

  it('never shows the secret again when going back', async () => {
    server.use(...base());
    renderApp('/settings/inboxes/new');
    const user = userEvent.setup();
    await toAccountStep(user);
    await fillAccount(user, 'secret-value');
    await user.click(await screen.findByRole('button', { name: 'Atrás' }));
    expect(await screen.findByLabelText('Token')).toHaveValue('');
    // What is not secret stays.
    expect(screen.getByLabelText('Cuenta')).toHaveValue('acct-1');
  });

  it('sends the person back to the account when the credentials are rejected', async () => {
    server.use(
      ...base(),
      http.post('*/api/v1/inboxes', () => problem(422, 'credentials_rejected')),
    );
    renderApp('/settings/inboxes/new');
    const user = userEvent.setup();
    await toAccountStep(user);
    await fillAccount(user, 'wrong');
    await user.type(await screen.findByLabelText('Nombre'), 'Ventas');
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));
    await user.click(await screen.findByRole('button', { name: 'Crear bandeja' }));

    expect(await screen.findByText(/El canal rechazó las credenciales/)).toBeInTheDocument();
    expect(await screen.findByLabelText('Token')).toHaveValue('');
    expect(screen.getByLabelText('Cuenta')).toHaveValue('acct-1');
  });

  it('offers to retry when the channel is down, without losing what was typed', async () => {
    const bodies: { credentials: { token: string } }[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/inboxes', async ({ request }) => {
        bodies.push((await request.json()) as { credentials: { token: string } });
        return bodies.length === 1 ? problem(503, 'provider_unavailable') : HttpResponse.json(CREATED, { status: 201 });
      }),
    );
    const { router } = renderApp('/settings/inboxes/new');
    const user = userEvent.setup();
    await toAccountStep(user);
    await fillAccount(user, 'keep-me');
    await user.type(await screen.findByLabelText('Nombre'), 'Ventas');
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));
    await user.click(await screen.findByRole('button', { name: 'Crear bandeja' }));

    expect(await screen.findByText(/No se pudo contactar con el canal/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Reintentar' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/settings/inboxes/new1'));
    expect(bodies.map((b) => b.credentials.token)).toEqual(['keep-me', 'keep-me']);
  });

  it('links to the inbox that already has the account', async () => {
    server.use(
      ...base(),
      http.post('*/api/v1/inboxes', () => problem(409, 'already_connected', { meta: { inbox_id: 'new1' } })),
    );
    renderApp('/settings/inboxes/new');
    const user = userEvent.setup();
    await toAccountStep(user);
    await fillAccount(user, 'x');
    await user.type(await screen.findByLabelText('Nombre'), 'Ventas');
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));
    await user.click(await screen.findByRole('button', { name: 'Crear bandeja' }));

    expect(await screen.findByText(/ya tiene esta cuenta conectada/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Ver la bandeja que la tiene' })).toHaveAttribute(
      'href',
      '/settings/inboxes/new1',
    );
  });

  it('shows the generic account-in-use message without naming anybody', async () => {
    server.use(
      ...base(),
      http.post('*/api/v1/inboxes', () => problem(409, 'external_id_in_use')),
    );
    renderApp('/settings/inboxes/new');
    const user = userEvent.setup();
    await toAccountStep(user);
    await fillAccount(user, 'x');
    await user.type(await screen.findByLabelText('Nombre'), 'Ventas');
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));
    await user.click(await screen.findByRole('button', { name: 'Crear bandeja' }));
    expect(await screen.findByText('Esta cuenta ya está en uso.')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Ver la bandeja que la tiene' })).not.toBeInTheDocument();
  });
});
