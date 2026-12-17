import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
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
const ANA = {
  user_id: ME.id,
  display_name: 'Ana',
  email: 'ana@example.com',
  role: 'admin' as const,
  joined_at: '2026-12-02T10:00:00Z',
};

const INBOX = {
  id: 'w1',
  name: 'Web',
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
    external_id: 'KEY-PUBLIC-0000000000',
    config: { website_url: 'https://shop.example.com', widget_id: 'KEY-PUBLIC-0000000000' },
    credentials_set: true,
    connected_at: '2026-12-01T10:00:00Z',
    disconnected_at: null,
    webhook_url: null,
  },
};

const PROVIDERS = {
  items: [
    {
      key: 'webchat',
      fields: [
        { key: 'website_url', kind: 'config', required: true },
        { key: 'widget_id', kind: 'config', required: false, generated: true },
        { key: 'hmac_secret', kind: 'secret', required: false, generated: true },
      ],
      capabilities: {
        reply_window_hours: 0,
        templates: false,
        webhook_verification: false,
        webhook_registration: false,
        max_text_length: 4000,
      },
    },
  ],
};

const SETTINGS = {
  version: 0,
  color: '#1f93ff',
  welcome_title: 'Hola',
  welcome_tagline: 'Te respondemos enseguida',
  reply_time: 'few_minutes',
  position: 'right',
  locale: 'es',
  prechat_enabled: false,
  prechat_message: '',
  prechat_name: 'optional',
  prechat_email: 'required',
  prechat_phone: 'off',
  email_collect: true,
  end_conversation: true,
  allowed_domains: [],
  hmac_required: false,
};

const SCRIPT = '<script>(function(){ /* omni */ })()</script>';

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

function base(role: 'admin' | 'agent' = 'admin') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [ANA] })),
    http.get('*/api/v1/providers', () => HttpResponse.json(PROVIDERS)),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/me/availability', () => HttpResponse.json({ status: 'online' })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [INBOX] })),
  ];
}

describe('web chat inbox tabs', () => {
  it('saves the appearance with the version it loaded and shows it in the preview', async () => {
    const bodies: Record<string, unknown>[] = [];
    let current = { ...SETTINGS };
    server.use(
      ...base(),
      http.get('*/api/v1/inboxes/w1', () => HttpResponse.json({ ...INBOX, my_access: 'admin' })),
      http.get('*/api/v1/inboxes/w1/webchat', () => HttpResponse.json(current)),
      http.put('*/api/v1/inboxes/w1/webchat', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        if (bodies.length === 1) {
          current = { ...SETTINGS, welcome_title: 'De otra persona', version: 1 };
          return problem(409, 'version_conflict');
        }
        current = { ...(body as typeof SETTINGS), version: 2 };
        return HttpResponse.json(current);
      }),
    );
    renderApp('/settings/inboxes/w1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Apariencia' }));
    const title = await screen.findByLabelText('Título de bienvenida');
    await user.clear(title);
    await user.type(title, '¡Bienvenido!');
    expect(within(screen.getByRole('region', { name: 'Vista previa' })).getByText('¡Bienvenido!')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText(/Otra persona cambió estos ajustes/)).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({
      version: 0,
      welcome_title: '¡Bienvenido!',
      color: '#1f93ff',
      allowed_domains: [],
    });

    await user.click(screen.getByRole('button', { name: 'Cargar los cambios' }));
    await waitFor(() => expect(screen.getByLabelText('Título de bienvenida')).toHaveValue('De otra persona'));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Cambios guardados.')).toBeInTheDocument();
    expect(bodies[1]).toMatchObject({ version: 1, welcome_title: 'De otra persona' });
  });

  it('checks the allowed sites before saving and warns when the list is empty', async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/inboxes/w1', () => HttpResponse.json(INBOX)),
      http.get('*/api/v1/inboxes/w1/webchat', () => HttpResponse.json(SETTINGS)),
      http.put('*/api/v1/inboxes/w1/webchat', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        return HttpResponse.json({ ...body, version: 1 });
      }),
    );
    renderApp('/settings/inboxes/w1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Seguridad' }));
    expect(await screen.findByText(/funciona en cualquier sitio/)).toBeInTheDocument();
    const domains = screen.getByLabelText('Sitios permitidos');
    await user.type(domains, 'https://Shop.example.com/cart{Enter}tienda@ejemplo{Enter}*.example.org');
    expect(screen.getByText(/Revisa estos sitios: tienda@ejemplo/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(bodies).toHaveLength(0);

    await user.clear(domains);
    await user.type(domains, 'https://Shop.example.com/cart{Enter}*.example.org');
    await user.click(screen.getByLabelText('Exigir visitantes identificados'));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Cambios guardados.')).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({ allowed_domains: ['shop.example.com', '*.example.org'], hmac_required: true });
  });

  it('shows the code to paste and keeps the identity secret hidden until asked, then rotates it', async () => {
    let rotated = false;
    server.use(
      ...base(),
      http.get('*/api/v1/inboxes/w1', () => HttpResponse.json(INBOX)),
      http.get('*/api/v1/inboxes/w1/webchat/install', () =>
        HttpResponse.json({
          key: 'KEY-PUBLIC-0000000000',
          widget_url: 'https://widget.example.com',
          script: SCRIPT,
          hmac_secret: 'SECRET-ONE',
          hmac_previous_until: null,
        }),
      ),
      http.post('*/api/v1/inboxes/w1/webchat/hmac-secret/rotate', () => {
        rotated = true;
        return HttpResponse.json({
          key: 'KEY-PUBLIC-0000000000',
          widget_url: 'https://widget.example.com',
          script: SCRIPT,
          hmac_secret: 'SECRET-TWO',
          hmac_previous_until: '2099-01-01T12:00:00Z',
        });
      }),
    );
    renderApp('/settings/inboxes/w1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Instalación' }));
    expect(await screen.findByLabelText('Código del widget')).toHaveValue(SCRIPT);
    expect(screen.queryByDisplayValue('SECRET-ONE')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Mostrar' }));
    expect(screen.getByDisplayValue('SECRET-ONE')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Rotar el secreto' }));
    await user.click(await screen.findByRole('button', { name: 'Rotar' }));
    expect(await screen.findByText('Secreto nuevo creado.')).toBeInTheDocument();
    expect(rotated).toBe(true);
    expect(screen.getByDisplayValue('SECRET-TWO')).toBeInTheDocument();
    expect(screen.getByText(/El secreto anterior sigue valiendo hasta/)).toBeInTheDocument();
  });

  it('agents do not see the widget settings', async () => {
    server.use(
      ...base('agent'),
      http.get('*/api/v1/inboxes/w1', () => HttpResponse.json({ ...INBOX, my_access: 'member' })),
    );
    renderApp('/settings/inboxes/w1');
    expect(await screen.findByRole('tab', { name: 'General' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Instalación' })).not.toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Apariencia' })).not.toBeInTheDocument();
  });
});

describe('new web chat inbox', () => {
  it('asks only for the site and sends nothing that omni makes itself', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      ...base(),
      http.post('*/api/v1/inboxes', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(INBOX, { status: 201 });
      }),
      http.get('*/api/v1/inboxes/w1', () => HttpResponse.json(INBOX)),
    );
    renderApp('/settings/inboxes/new');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('radio', { name: 'Chat web' }));
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));
    await user.type(await screen.findByLabelText('Dirección del sitio'), 'https://shop.example.com');
    expect(screen.queryByLabelText('Identificador del widget')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('hmac_secret')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));
    await user.type(screen.getByLabelText('Nombre'), 'Web');
    await user.click(screen.getByRole('button', { name: 'Siguiente' }));
    await user.click(screen.getByRole('button', { name: 'Crear bandeja' }));
    await waitFor(() => expect(body).not.toBeNull());
    expect(body).toMatchObject({
      provider: 'webchat',
      config: { website_url: 'https://shop.example.com' },
      credentials: {},
    });
  });
});
