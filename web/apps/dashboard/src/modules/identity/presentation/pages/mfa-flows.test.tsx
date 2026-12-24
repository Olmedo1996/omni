import { getGetMeMockHandler, getListMyTenantsMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { renderApp } from '@/test/render-app';

// Two-step sign-in screens (spec 0036): the second step at login, the setup a company requires
// at login, the profile card and the redirect when a company request asks for it.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'dev@omni.local',
  display_name: 'Dev',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const SETUP = {
  otpauth_url: 'otpauth://totp/omni:dev%40omni.local?secret=JBSWY3DPEHPK3PXP&issuer=omni',
  secret: 'JBSWY3DPEHPK3PXP',
  qr_svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>',
};
const CODES = ['ABCDE-FGHJK', 'LMNPQ-RSTUV'];

const server = setupServer(
  getListMyTenantsMockHandler({
    items: [{ id: '0193a6a4-0000-7000-8000-00000000ac00', name: 'Acme', role: 'admin', last_used_at: null }],
    active_tenant_id: '0193a6a4-0000-7000-8000-00000000ac00',
  }),
);
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

/** A backend whose login asks for a second step in `mode`; the session opens after it. */
function mfaLoginBackend(mode: 'verify' | 'enroll') {
  let signedIn = false;
  const steps: unknown[] = [];
  server.use(
    http.get('*/api/v1/me', () => (signedIn ? HttpResponse.json(ME) : problem(401, 'unauthorized'))),
    http.post('*/api/v1/auth/login', () => HttpResponse.json({ challenge: 'ch-1', mode }, { status: 202 })),
    http.post('*/api/v1/auth/login/mfa/enroll', () => HttpResponse.json(SETUP)),
    http.post('*/api/v1/auth/login/mfa', async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      steps.push(body);
      if (body.code === '000000') return problem(422, 'invalid_mfa_code');
      signedIn = true;
      return HttpResponse.json(mode === 'enroll' ? { user: ME, backup_codes: CODES } : { user: ME });
    }),
  );
  return steps;
}

async function fillLogin() {
  const user = userEvent.setup();
  await user.type(await screen.findByLabelText('Email'), 'dev@omni.local');
  await user.type(screen.getByLabelText('Contraseña'), 'omni-dev-password');
  await user.keyboard('{Enter}');
  return user;
}

describe('login second step', () => {
  it('asks for the app code, explains a wrong one and lets a backup code in', async () => {
    const steps = mfaLoginBackend('verify');
    renderApp('/login');
    const user = await fillLogin();

    expect(await screen.findByRole('heading', { name: 'Verificación en dos pasos' })).toBeInTheDocument();
    await user.type(screen.getByLabelText('Código de 6 dígitos'), '000000');
    await user.keyboard('{Enter}');
    expect(await screen.findByText('El código no es correcto o ya se usó.')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Usar un código de respaldo' }));
    await user.type(screen.getByLabelText('Código de respaldo'), 'abcde-fghjk');
    await user.click(screen.getByRole('button', { name: 'Verificar' }));
    await waitFor(() => expect(window.location.pathname).not.toBe('/login'));
    expect(steps).toEqual([
      { challenge: 'ch-1', code: '000000' },
      { challenge: 'ch-1', backup_code: 'abcde-fghjk' },
    ]);
  });

  it('remembers this browser when the person ticks the box (spec 0046)', async () => {
    const steps = mfaLoginBackend('verify');
    renderApp('/login');
    const user = await fillLogin();

    const remember = await screen.findByRole('checkbox', { name: 'Recordar este dispositivo durante 30 días' });
    expect(remember).not.toBeChecked();
    await user.click(remember);
    await user.type(screen.getByLabelText('Código de 6 dígitos'), '123456');
    await user.keyboard('{Enter}');
    await waitFor(() => expect(window.location.pathname).not.toBe('/login'));
    expect(steps).toEqual([{ challenge: 'ch-1', code: '123456', remember_device: true }]);
  });

  it('sets it up when the company requires it and shows the backup codes once', async () => {
    mfaLoginBackend('enroll');
    renderApp('/login');
    const user = await fillLogin();

    expect(
      await screen.findByRole('heading', { name: 'Tu empresa exige la verificación en dos pasos' }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Empezar' }));
    expect(await screen.findByRole('img', { name: 'Código QR para tu app autenticadora' })).toBeInTheDocument();
    expect(screen.getByText(SETUP.secret, { exact: false })).toBeInTheDocument();
    await user.type(screen.getByLabelText('Código de 6 dígitos'), '123456');
    await user.click(screen.getByRole('button', { name: 'Verificar' }));

    expect(await screen.findByText(CODES[0] as string)).toBeInTheDocument();
    const next = screen.getByRole('button', { name: 'Continuar' });
    expect(next).toBeDisabled();
    await user.click(screen.getByLabelText('Los guardé en un lugar seguro'));
    await user.click(next);
    await waitFor(() => expect(window.location.pathname).not.toBe('/login'));
  });
});

describe('profile card', () => {
  it('turns it on with the password and a code, then off', async () => {
    let enabled = false;
    server.use(
      getGetMeMockHandler(ME),
      http.get('*/api/v1/me/devices', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/sessions', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/mfa', () =>
        HttpResponse.json({
          enabled,
          pending: false,
          backup_codes_left: enabled ? CODES.length : 0,
          required_by: [],
        }),
      ),
      http.post('*/api/v1/me/mfa', () => HttpResponse.json(SETUP)),
      http.post('*/api/v1/me/mfa/verify', () => {
        enabled = true;
        return HttpResponse.json({ backup_codes: CODES });
      }),
      http.post('*/api/v1/me/mfa/disable', () => {
        enabled = false;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/profile');
    const user = userEvent.setup();
    expect(await screen.findByText('Desactivada')).toBeInTheDocument();
    // The password card has its own "current password": stay inside the two-step card.
    const card = () => within(screen.getByRole('region', { name: 'Verificación en dos pasos' }));
    await user.click(card().getByRole('button', { name: 'Activar' }));
    await user.type(card().getByLabelText('Contraseña actual'), 'omni-dev-password');
    await user.click(card().getByRole('button', { name: 'Continuar' }));
    await user.type(await screen.findByLabelText('Código de 6 dígitos'), '123456');
    await user.click(screen.getByRole('button', { name: 'Verificar' }));
    await user.click(await screen.findByLabelText('Los guardé en un lugar seguro'));
    await user.click(screen.getByRole('button', { name: 'Continuar' }));
    expect(await screen.findByText('Verificación en dos pasos activada.')).toBeInTheDocument();
    expect(await screen.findByText('Te quedan 2 códigos de respaldo.')).toBeInTheDocument();
    // Two codes left out of ten: the card asks for new ones.
    expect(screen.getByText('Te quedan pocos códigos de respaldo: genera códigos nuevos.')).toBeInTheDocument();

    await user.click(card().getByRole('button', { name: 'Desactivar' }));
    await user.type(card().getByLabelText('Contraseña actual'), 'omni-dev-password');
    await user.type(card().getByLabelText('Código de 6 dígitos'), '123456');
    await user.click(card().getByRole('button', { name: 'Desactivar' }));
    expect(await screen.findByText('Verificación en dos pasos desactivada.')).toBeInTheDocument();
  });

  it('opens the setup at once when a company sent the person here', async () => {
    server.use(
      getGetMeMockHandler(ME),
      http.get('*/api/v1/me/sessions', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/mfa', () =>
        HttpResponse.json({ enabled: false, pending: false, backup_codes_left: 0, required_by: ['Acme'] }),
      ),
    );
    renderApp('/settings/profile?mfa=required');
    const card = within(await screen.findByRole('region', { name: 'Verificación en dos pasos' }));
    expect(
      await card.findByText('Tu empresa exige la verificación en dos pasos. Configúrala para seguir trabajando.'),
    ).toBeInTheDocument();
    // The setup opens right after the status arrives, in the next render.
    expect(await card.findByLabelText('Contraseña actual')).toBeInTheDocument();
  });
});

describe('remembered devices (spec 0046)', () => {
  it('lists them on the profile and forgets one', async () => {
    let items = [
      {
        id: 'd1',
        label: 'Chrome · macOS',
        created_at: '2026-12-01T10:00:00Z',
        last_used_at: '2026-12-20T10:00:00Z',
        expires_at: '2026-12-31T10:00:00Z',
        current: true,
      },
      {
        id: 'd2',
        label: 'Firefox · Linux',
        created_at: '2026-12-02T10:00:00Z',
        expires_at: '2027-01-01T10:00:00Z',
        current: false,
      },
    ];
    const forgotten: string[] = [];
    server.use(
      getGetMeMockHandler(ME),
      http.get('*/api/v1/me/mfa', () =>
        HttpResponse.json({ enabled: true, pending: false, backup_codes_left: 10, required_by: [] }),
      ),
      http.get('*/api/v1/me/sessions', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/sso-links', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/devices', () => HttpResponse.json({ items })),
      http.delete('*/api/v1/me/devices/:id', ({ params }) => {
        forgotten.push(String(params.id));
        items = items.filter((d) => d.id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/profile');
    const user = userEvent.setup();

    const list = await screen.findByRole('list', { name: 'Dispositivos recordados' });
    expect(within(list).getByText('Chrome · macOS')).toBeInTheDocument();
    expect(within(list).getByText('Este dispositivo')).toBeInTheDocument();
    expect(within(list).getByText(/todavía sin usar/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Olvidar todos' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Olvidar Firefox · Linux' }));
    expect(await screen.findByText('Ese dispositivo volverá a pedir el código.')).toBeInTheDocument();
    expect(forgotten).toEqual(['d2']);
    await waitFor(() => expect(within(list).queryByText('Firefox · Linux')).not.toBeInTheDocument());
  });
});

describe('passkeys (spec 0046)', () => {
  it('offers only the passkey to someone without the app', async () => {
    server.use(
      http.get('*/api/v1/me', () => problem(401, 'unauthorized')),
      http.post('*/api/v1/auth/login', () =>
        HttpResponse.json({ challenge: 'ch-1', mode: 'verify', has_app: false, has_passkey: true }, { status: 202 }),
      ),
      http.post('*/api/v1/auth/passkey/options', () =>
        HttpResponse.json({ token: 't', options: { publicKey: { challenge: 'AQID' } } }),
      ),
    );
    renderApp('/login');
    const user = await fillLogin();

    const passkey = await screen.findByRole('button', { name: 'Usar una passkey' });
    expect(screen.queryByLabelText('Código de 6 dígitos')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Usar un código de respaldo' })).not.toBeInTheDocument();
    // This test browser has no passkeys: the person is told so instead of a silent failure.
    await user.click(passkey);
    expect(await screen.findByText('Este navegador no puede usar passkeys.')).toBeInTheDocument();
  });

  it('lists, renames and removes passkeys in the profile', async () => {
    let items = [
      { id: 'p1', name: 'Passkey', created_at: '2026-12-20T10:00:00Z', synced: true },
      {
        id: 'p2',
        name: 'Llave USB',
        created_at: '2026-12-21T10:00:00Z',
        last_used_at: '2026-12-22T10:00:00Z',
        synced: false,
      },
    ];
    const calls: unknown[] = [];
    server.use(
      getGetMeMockHandler(ME),
      http.get('*/api/v1/me/mfa', () =>
        HttpResponse.json({ enabled: false, pending: false, backup_codes_left: 0, passkeys: 2, required_by: [] }),
      ),
      http.get('*/api/v1/me/sessions', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/sso-links', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/devices', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/passkeys', () => HttpResponse.json({ items })),
      http.patch('*/api/v1/me/passkeys/:id', async ({ params, request }) => {
        const body = (await request.json()) as { name: string };
        calls.push(['rename', params.id, body]);
        items = items.map((p) => (p.id === params.id ? { ...p, name: body.name } : p));
        return HttpResponse.json(items.find((p) => p.id === params.id));
      }),
      http.post('*/api/v1/me/passkeys/:id/remove', async ({ params, request }) => {
        const body = await request.json();
        calls.push(['remove', params.id, body]);
        if (params.id === 'p2') return problem(409, 'last_factor');
        items = items.filter((p) => p.id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/profile');
    const user = userEvent.setup();

    const list = await screen.findByRole('list', { name: 'Passkeys' });
    expect(within(list).getByText('Sincronizada')).toBeInTheDocument();
    expect(within(list).getByText('Llave USB')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Renombrar Passkey' }));
    const name = screen.getByLabelText('Nombre de la passkey');
    await user.clear(name);
    await user.type(name, 'Teléfono{Enter}');
    expect(await screen.findByText('Nombre guardado.')).toBeInTheDocument();
    await waitFor(() => expect(within(list).getByText('Teléfono')).toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'Borrar Llave USB' }));
    await user.type(within(list).getByLabelText('Contraseña actual'), 'omni-dev-password{Enter}');
    expect(await screen.findByText(/esta es tu única forma de darlos/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Borrar Teléfono' }));
    await user.type(within(list).getByLabelText('Contraseña actual'), 'omni-dev-password{Enter}');
    expect(await screen.findByText('Passkey borrada.')).toBeInTheDocument();
    expect(calls).toEqual([
      ['rename', 'p1', { name: 'Teléfono' }],
      ['remove', 'p2', { password: 'omni-dev-password' }],
      ['remove', 'p1', { password: 'omni-dev-password' }],
    ]);
  });
});
