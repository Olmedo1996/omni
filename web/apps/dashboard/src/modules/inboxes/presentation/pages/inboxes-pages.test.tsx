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
const EVA = {
  user_id: '0193a6a4-0000-7000-8000-0000000000e1',
  display_name: 'Eva',
  email: 'eva@example.com',
  role: 'agent' as const,
  joined_at: '2026-12-02T10:00:00Z',
};
const ANA = { ...EVA, user_id: ME.id, display_name: 'Ana', email: 'ana@example.com', role: 'admin' as const };
const WEBHOOK = 'https://app.example.com/webhooks/dev_fake/TOKEN-OF-THE-WEBHOOK';

const inbox = (over: Record<string, unknown> = {}) => ({
  id: 'i1',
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
    connected_at: '2026-12-01T10:00:00Z',
    disconnected_at: null,
    webhook_url: WEBHOOK,
  },
  ...over,
});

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

function as(role: 'admin' | 'supervisor' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [ANA, EVA] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

describe('/settings/inboxes', () => {
  it('admins see the inboxes with their state and a way to create one', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/providers', () => HttpResponse.json(PROVIDERS)),
      http.get('*/api/v1/inboxes', () =>
        HttpResponse.json({
          items: [
            inbox(),
            inbox({ id: 'i2', name: 'Soporte', connection: { ...inbox().connection, status: 'disconnected' } }),
          ],
        }),
      ),
    );
    renderApp('/settings/inboxes');
    expect(await screen.findByRole('link', { name: 'Abrir Ventas' })).toBeInTheDocument();
    expect(screen.getByText('Conectada')).toBeInTheDocument();
    expect(screen.getByText('Desconectada')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Nueva bandeja' })).toBeInTheDocument();
  });

  it('explains when there are no channels to connect and disables creating', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/providers', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
    );
    renderApp('/settings/inboxes');
    expect(await screen.findByText('Todavía no hay canales disponibles para conectar.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Nueva bandeja' })).toBeDisabled();
    expect(screen.getByText('Aún no hay bandejas')).toBeInTheDocument();
  });

  it('agents see only their inboxes and cannot create', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/inboxes', () =>
        HttpResponse.json({
          items: [inbox({ my_access: 'member', connection: { provider: 'dev_fake', status: 'active' } })],
        }),
      ),
    );
    renderApp('/settings/inboxes');
    expect(await screen.findByRole('link', { name: 'Abrir Ventas' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Nueva bandeja' })).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Mostrar archivadas')).not.toBeInTheDocument();
  });

  it('shows the error when the list cannot be loaded', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/inboxes', () => problem(403, 'forbidden')),
    );
    renderApp('/settings/inboxes');
    // The query retries once before giving up.
    expect(await screen.findByText('Tu rol no permite hacer esto.', {}, { timeout: 4000 })).toBeInTheDocument();
  });
});

describe('/settings/inboxes/$inboxId', () => {
  it('saves with the version and explains a conflict with a reload', async () => {
    let version = 1;
    const bodies: unknown[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox({ version }))),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
      http.patch('*/api/v1/inboxes/i1', async ({ request }) => {
        bodies.push(await request.json());
        if (bodies.length === 1) {
          version = 4;
          return problem(409, 'version_conflict');
        }
        return HttpResponse.json(inbox({ name: 'Ventas 2', version: 5 }));
      }),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    const name = await screen.findByLabelText('Nombre');
    await user.clear(name);
    await user.type(name, 'Ventas 2');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText(/Alguien cambió esto/)).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({ name: 'Ventas 2', version: 1 });

    await user.click(screen.getByRole('button', { name: 'Recargar' }));
    await waitFor(() => expect(screen.queryByText(/Alguien cambió esto/)).not.toBeInTheDocument());
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Guardado.')).toBeInTheDocument();
    expect(bodies[1]).toMatchObject({ version: 4 });
  });

  it('admins choose the kinds of file the inbox accepts from its customers (spec 0029)', async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () =>
        HttpResponse.json(inbox({ incoming_file_kinds: ['image', 'audio', 'video', 'document'] })),
      ),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
      http.patch('*/api/v1/inboxes/i1', async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json(inbox({ version: 2, incoming_file_kinds: ['image', 'archive'] }));
      }),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    const zip = await screen.findByRole('checkbox', { name: 'Comprimidos (ZIP)' });
    expect(zip).not.toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Imágenes' })).toBeChecked();
    await user.click(zip);
    await user.click(screen.getByRole('checkbox', { name: 'Audio' }));
    await user.click(screen.getByRole('checkbox', { name: 'Vídeo' }));
    await user.click(screen.getByRole('checkbox', { name: 'Documentos (PDF, Word, Excel, texto)' }));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Guardado.')).toBeInTheDocument();
    expect(bodies[0]?.incoming_file_kinds).toEqual(['image', 'archive']);
    expect(screen.getByRole('checkbox', { name: 'Comprimidos (ZIP)' })).toBeChecked();
  });

  it('a member sees the settings read-only and no connection details', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/inboxes/i1', () =>
        HttpResponse.json(inbox({ my_access: 'member', connection: { provider: 'dev_fake', status: 'active' } })),
      ),
      http.get('*/api/v1/inboxes/i1/members', () => HttpResponse.json({ items: [ANA, EVA] })),
    );
    renderApp('/settings/inboxes/i1');
    expect(await screen.findByLabelText('Nombre')).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Guardar' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Archivar bandeja' })).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('tab', { name: 'Miembros' }));
    expect(await screen.findByText('eva@example.com')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Quitar/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Conexión' }));
    expect(screen.getByText('Solo un administrador ve los datos de la conexión.')).toBeInTheDocument();
    expect(screen.queryByText(/TOKEN-OF-THE-WEBHOOK/)).not.toBeInTheDocument();
  });

  it('admins add and remove members, asking before removing', async () => {
    let members: (typeof ANA | typeof EVA)[] = [ANA];
    const added: unknown[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox())),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/inboxes/i1/members', () => HttpResponse.json({ items: members })),
      http.post('*/api/v1/inboxes/i1/members', async ({ request }) => {
        added.push(await request.json());
        members = [ANA, EVA];
        return HttpResponse.json({ items: members });
      }),
      http.delete(`*/api/v1/inboxes/i1/members/${EVA.user_id}`, () => {
        members = [ANA];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Miembros' }));
    // Only the people who are not in the inbox can be chosen.
    await user.click(await screen.findByRole('combobox', { name: 'Añadir a una persona' }));
    expect(screen.queryByRole('option', { name: 'Ana' })).not.toBeInTheDocument();
    await user.click(await screen.findByRole('option', { name: 'Eva' }));
    await user.click(screen.getByRole('button', { name: 'Añadir' }));
    expect(await screen.findByText('eva@example.com')).toBeInTheDocument();
    expect(added).toEqual([{ user_ids: [EVA.user_id] }]);

    await user.click(screen.getByRole('button', { name: 'Quitar a Eva' }));
    await user.click(screen.getByRole('button', { name: 'Sí, quitar' }));
    await waitFor(() => expect(screen.queryByText('eva@example.com')).not.toBeInTheDocument());
  });

  it('admins see the webhook URL, disconnect after confirming and then reconnect without ever seeing a secret', async () => {
    let status: 'active' | 'disconnected' = 'active';
    const reconnectBodies: unknown[] = [];
    const current = () =>
      inbox({
        connection: {
          ...inbox().connection,
          status,
          webhook_url: status === 'active' ? WEBHOOK : null,
        },
      });
    server.use(
      ...as('admin'),
      http.get('*/api/v1/providers', () => HttpResponse.json(PROVIDERS)),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(current())),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
      http.post('*/api/v1/inboxes/i1/disconnect', () => {
        status = 'disconnected';
        return new HttpResponse(null, { status: 204 });
      }),
      http.post('*/api/v1/inboxes/i1/reconnect', async ({ request }) => {
        reconnectBodies.push(await request.json());
        if (reconnectBodies.length === 1) return problem(422, 'credentials_rejected');
        status = 'active';
        return HttpResponse.json(current());
      }),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Conexión' }));
    expect(await screen.findByDisplayValue(WEBHOOK)).toHaveAttribute('readonly');

    await user.click(screen.getByRole('button', { name: 'Desconectar' }));
    await user.click(screen.getByRole('button', { name: 'Sí, desconectar' }));
    // The account is prefilled and the secret is a password field, empty.
    const form = await screen.findByRole('form', { name: 'Reconectar' });
    expect(screen.queryByRole('form', { name: 'Actualizar credenciales' })).not.toBeInTheDocument();
    const token = within(form).getByLabelText('Token');
    expect(token).toHaveAttribute('type', 'password');
    expect(token).toHaveValue('');
    expect(within(form).getByLabelText('Cuenta')).toHaveValue('acct-1');

    await user.type(token, 'wrong-secret');
    await user.click(screen.getByRole('button', { name: 'Reconectar' }));
    expect(await screen.findByText(/El canal rechazó las credenciales/)).toBeInTheDocument();
    expect(reconnectBodies[0]).toEqual({ config: { account: 'acct-1' }, credentials: { token: 'wrong-secret' } });

    await user.clear(screen.getByLabelText('Token'));
    await user.type(screen.getByLabelText('Token'), 'right-secret');
    await user.click(screen.getByRole('button', { name: 'Reconectar' }));
    expect(await screen.findByText(/Reconectada\./)).toBeInTheDocument();
    expect(screen.queryByDisplayValue('right-secret')).not.toBeInTheDocument();
  });

  it('shows not found as an error with a way back', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/zzz', () => problem(404, 'not_found')),
    );
    renderApp('/settings/inboxes/zzz');
    expect(await screen.findByText('No existe o ya no tienes acceso.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Volver a las bandejas' })).toBeInTheDocument();
  });

  it('shows the WhatsApp number, the verify token and replaces a rejected token without changing the URL', async () => {
    let state: 'ok' | 'invalid' = 'invalid';
    const bodies: unknown[] = [];
    const wa = () =>
      inbox({
        connection: {
          provider: 'whatsapp',
          status: 'active',
          external_id: '100000000000001',
          config: {
            phone_number_id: '100000000000001',
            business_account_id: '200000000000001',
            display_phone_number: '+54 9 11 5555-0000',
            verified_name: 'Acme Ventas',
          },
          credentials_set: true,
          connected_at: '2026-12-01T10:00:00Z',
          disconnected_at: null,
          webhook_url: 'https://app.example.com/webhooks/whatsapp/TOKEN-WA',
          verify_token: 'TOKEN-WA',
          credentials_state: state,
        },
      });
    server.use(
      ...as('admin'),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/providers', () =>
        HttpResponse.json({
          items: [
            {
              key: 'whatsapp',
              fields: [
                { key: 'phone_number_id', kind: 'config', required: true },
                { key: 'business_account_id', kind: 'config', required: true },
                { key: 'access_token', kind: 'secret', required: true },
                { key: 'app_secret', kind: 'secret', required: true },
              ],
              capabilities: {
                reply_window_hours: 24,
                templates: true,
                webhook_verification: true,
                max_text_length: 4096,
              },
            },
          ],
        }),
      ),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(wa())),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [wa()] })),
      http.put('*/api/v1/inboxes/i1/credentials', async ({ request }) => {
        bodies.push(await request.json());
        if (bodies.length === 1) return problem(422, 'credentials_missing_permission');
        state = 'ok';
        return HttpResponse.json(wa());
      }),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Conexión' }));
    expect(await screen.findByText('+54 9 11 5555-0000')).toBeInTheDocument();
    expect(screen.getByText('Acme Ventas')).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Token de verificación' })).toHaveValue('TOKEN-WA');
    expect(screen.getByText(/El canal rechazó el token al enviar/)).toBeInTheDocument();
    expect(screen.getAllByText('Token inválido').length).toBeGreaterThan(0);

    const form = screen.getByRole('form', { name: 'Actualizar credenciales' });
    expect(within(form).queryByLabelText('Identificador del número de teléfono')).not.toBeInTheDocument();
    const token = within(form).getByLabelText('Token de acceso');
    expect(token).toHaveAttribute('type', 'password');
    await user.type(token, 'EAAG-short');
    await user.type(within(form).getByLabelText('Clave secreta de la app'), 'appsecret0123456');
    await user.click(within(form).getByRole('button', { name: 'Guardar credenciales' }));
    expect(await within(form).findByText(/no tiene los permisos necesarios/)).toBeInTheDocument();
    expect(bodies[0]).toEqual({ credentials: { access_token: 'EAAG-short', app_secret: 'appsecret0123456' } });

    await user.clear(token);
    await user.type(token, 'EAAG-good');
    await user.click(within(form).getByRole('button', { name: 'Guardar credenciales' }));
    expect(await screen.findByText(/Credenciales actualizadas/)).toBeInTheDocument();
    expect(screen.queryByText(/El canal rechazó el token al enviar/)).not.toBeInTheDocument();
    expect(screen.queryByDisplayValue('EAAG-good')).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'URL del webhook' })).toHaveValue(
      'https://app.example.com/webhooks/whatsapp/TOKEN-WA',
    );
  });

  it('shows the Telegram bot, why its webhook registration failed and registers it again', async () => {
    let registered = false;
    let attempts = 0;
    const tg = () =>
      inbox({
        connection: {
          provider: 'telegram',
          status: 'active',
          external_id: '7000000001',
          config: { bot_username: 'acme_ventas_bot', bot_name: 'Acme Ventas' },
          credentials_set: true,
          connected_at: '2026-12-01T10:00:00Z',
          disconnected_at: null,
          webhook_url: 'https://app.example.com/webhooks/telegram/TOKEN-TG',
          credentials_state: 'ok',
          webhook_registration: registered
            ? { state: 'registered', at: '2026-12-01T11:00:00Z' }
            : { state: 'failed', code: 'url_rejected', at: '2026-12-01T10:00:00Z' },
        },
      });
    server.use(
      ...as('admin'),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/providers', () =>
        HttpResponse.json({
          items: [
            {
              key: 'telegram',
              fields: [{ key: 'bot_token', kind: 'secret', required: true }],
              capabilities: {
                reply_window_hours: 0,
                templates: false,
                webhook_verification: false,
                webhook_registration: true,
                max_text_length: 4096,
              },
            },
          ],
        }),
      ),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(tg())),
      http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [tg()] })),
      http.post('*/api/v1/inboxes/i1/webhook-registration', () => {
        attempts++;
        if (attempts === 1) return problem(503, 'provider_unavailable');
        registered = true;
        return HttpResponse.json(tg());
      }),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Conexión' }));
    const bot = await screen.findByRole('link', { name: 'Abrir en Telegram: @acme_ventas_bot' });
    expect(bot).toHaveAttribute('href', 'https://t.me/acme_ventas_bot');
    expect(screen.getByText('Acme Ventas')).toBeInTheDocument();
    expect(screen.getByText(/no hace falta pegarla/)).toBeInTheDocument();
    expect(screen.getByText(/no acepta la URL pública de Omni/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Registrar de nuevo' }));
    expect(await screen.findByText(/No se pudo contactar con el canal/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Registrar de nuevo' }));
    expect(await screen.findByText(/Los mensajes llegan solos/)).toBeInTheDocument();
    expect(screen.queryByText(/no acepta la URL pública/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Registrar de nuevo' })).not.toBeInTheDocument();
    expect(attempts).toBe(2);
  });
});
