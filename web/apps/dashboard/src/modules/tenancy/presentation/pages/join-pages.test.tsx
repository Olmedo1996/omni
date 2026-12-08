import { getGetMeMockHandler, getPreviewInvitationMockHandler } from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';

import { setLocale } from '@/shared/i18n';
import { renderApp } from '@/test/render-app';

const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const TOKEN = 'tok_from_the_email';
const PREVIEW = {
  tenant_name: 'Acme',
  inviter_name: 'Ana',
  email: 'zoe@example.com',
  role: 'supervisor' as const,
  account_state: 'none' as const,
};
const ZOE = {
  id: '0193a6a4-0000-7000-8000-0000000000f1',
  email: 'zoe@example.com',
  display_name: 'Zoe',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
beforeEach(() => sessionStorage.clear());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

const noSession = () => http.get('*/api/v1/me', () => problem(401, 'unauthorized'));

describe('/invite', () => {
  it('keeps the token out of the URL and creates the account, then goes to the login', async () => {
    const tokens: string[] = [];
    let accepted: unknown;
    server.use(
      noSession(),
      getPreviewInvitationMockHandler(async ({ request }) => {
        tokens.push(((await request.json()) as { token: string }).token);
        return PREVIEW;
      }),
      http.post('*/api/v1/invitations/accept-new', async ({ request }) => {
        accepted = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { router } = renderApp(`/invite?token=${TOKEN}`);
    expect(await screen.findByText(/Ana te invita a/)).toBeInTheDocument();
    await waitFor(() => expect(router.state.location.href).toBe('/invite'));
    expect(sessionStorage.getItem('omni.invite_token')).toBe(TOKEN);
    expect(tokens).toEqual([TOKEN]);

    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Tu nombre'), 'Zoe');
    await user.type(screen.getByLabelText('Contraseña'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Crear cuenta y aceptar' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'));
    expect(router.state.location.search).toEqual({ email: 'zoe@example.com' });
    expect(accepted).toEqual({ token: TOKEN, display_name: 'Zoe', password: 'correct horse battery' });
    expect(sessionStorage.getItem('omni.invite_token')).toBeNull();
    expect(await screen.findByLabelText('Email')).toHaveValue('zoe@example.com');
  });

  it('in English shows it in English and creates the account in that language', async () => {
    let language: string | null = null;
    server.use(
      noSession(),
      getPreviewInvitationMockHandler(PREVIEW),
      http.post('*/api/v1/invitations/accept-new', ({ request }) => {
        language = request.headers.get('Accept-Language');
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await setLocale('en');
    renderApp(`/invite?token=${TOKEN}`);
    expect(await screen.findByText('Ana invites you to Acme as Supervisor (zoe@example.com).')).toBeInTheDocument();
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Your name'), 'Zoe');
    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Create account and accept' }));
    await waitFor(() => expect(language).toBe('en'));
  });

  it('with a confirmed account asks to log in and comes back to accept', async () => {
    server.use(noSession(), getPreviewInvitationMockHandler({ ...PREVIEW, account_state: 'verified' }));
    renderApp(`/invite?token=${TOKEN}`);
    const link = await screen.findByRole('link', { name: 'Inicia sesión para aceptar' });
    expect(link.getAttribute('href')).toContain('redirect=%2Finvite');
    expect(link.getAttribute('href')).not.toContain(TOKEN);
  });

  it('with a session accepts and enters the company', async () => {
    let active: string | null = null;
    server.use(
      getGetMeMockHandler(ZOE),
      getPreviewInvitationMockHandler({ ...PREVIEW, account_state: 'verified' }),
      http.post('*/api/v1/invitations/accept', () => {
        active = ACME;
        return HttpResponse.json({ id: ACME, name: 'Acme', role: 'supervisor' });
      }),
      http.get('*/api/v1/me/tenants', () =>
        HttpResponse.json({
          items: [{ id: ACME, name: 'Acme', role: 'supervisor', last_used_at: null }],
          active_tenant_id: active,
        }),
      ),
    );
    sessionStorage.setItem('omni.invite_token', TOKEN); // back from the login
    const { router } = renderApp('/invite');
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Aceptar la invitación' }));
    expect(await screen.findByRole('heading', { name: 'Bandeja' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/');
    expect(sessionStorage.getItem('omni.invite_token')).toBeNull();
  });

  it('for another email offers to log out, keeping the invitation', async () => {
    let signedIn = true;
    server.use(
      http.get('*/api/v1/me', () =>
        signedIn ? HttpResponse.json({ ...ZOE, email: 'max@example.com' }) : problem(401, 'unauthorized'),
      ),
      getPreviewInvitationMockHandler(PREVIEW),
      http.post('*/api/v1/invitations/accept', () => problem(403, 'invitation_email_mismatch')),
      http.post('*/api/v1/auth/logout', () => {
        signedIn = false;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp(`/invite?token=${TOKEN}`);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Aceptar la invitación' }));
    expect(await screen.findByText(/Esta invitación es para zoe@example.com/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cerrar sesión' }));
    expect(await screen.findByRole('button', { name: 'Crear cuenta y aceptar' })).toBeInTheDocument();
    expect(sessionStorage.getItem('omni.invite_token')).toBe(TOKEN);
  });

  it('after logging out there, choosing a language does not touch any account', async () => {
    let signedIn = true;
    let saves = 0;
    server.use(
      http.get('*/api/v1/me', () =>
        signedIn ? HttpResponse.json({ ...ZOE, email: 'max@example.com' }) : problem(401, 'unauthorized'),
      ),
      http.patch('*/api/v1/me', () => {
        saves++;
        return problem(401, 'unauthorized');
      }),
      getPreviewInvitationMockHandler(PREVIEW),
      http.post('*/api/v1/invitations/accept', () => problem(403, 'invitation_email_mismatch')),
      http.post('*/api/v1/auth/logout', () => {
        signedIn = false;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { router } = renderApp(`/invite?token=${TOKEN}`);
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Aceptar la invitación' }));
    await user.click(await screen.findByRole('button', { name: 'Cerrar sesión' }));
    await screen.findByRole('button', { name: 'Crear cuenta y aceptar' });

    await user.click(screen.getByRole('button', { name: 'Idioma' }));
    await user.click(screen.getByRole('menuitemradio', { name: 'English' }));
    expect(await screen.findByRole('button', { name: 'Create account and accept' })).toBeInTheDocument();
    expect(saves).toBe(0);
    expect(router.state.location.pathname).toBe('/invite');
  });

  it('an invalid link says so and forgets the token', async () => {
    server.use(
      noSession(),
      http.post('*/api/v1/invitations/preview', () => problem(400, 'invalid_token')),
    );
    renderApp(`/invite?token=${TOKEN}`);
    expect(await screen.findByText(/no es válido o ya se usó/)).toBeInTheDocument();
    expect(sessionStorage.getItem('omni.invite_token')).toBeNull();
  });
});

describe('/setup', () => {
  it('creates the first admin and goes to the login; a wrong code is explained', async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      http.get('*/api/v1/setup', () => HttpResponse.json({ available: true })),
      http.post('*/api/v1/setup', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        if (body.code === 'WRONG') return problem(403, 'invalid_setup_code');
        return new HttpResponse(null, { status: 201 });
      }),
    );
    const { router } = renderApp('/setup');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Código de instalación'), 'WRONG');
    await user.type(screen.getByLabelText('Email'), 'ana@example.com');
    await user.type(screen.getByLabelText('Tu nombre'), 'Ana');
    await user.type(screen.getByLabelText('Contraseña'), 'correct horse battery');
    await user.type(screen.getByLabelText('Nombre de la empresa'), 'Acme');
    await user.click(screen.getByRole('button', { name: 'Configurar' }));
    expect(await screen.findByText('El código de instalación no es correcto.')).toBeInTheDocument();

    await user.clear(screen.getByLabelText('Código de instalación'));
    await user.type(screen.getByLabelText('Código de instalación'), 'ABCD-EFGH');
    await user.click(screen.getByRole('button', { name: 'Configurar' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'));
    expect(bodies[1]).toMatchObject({
      code: 'ABCD-EFGH',
      email: 'ana@example.com',
      tenant_name: 'Acme',
      display_name: 'Ana',
    });
    expect(typeof bodies[1]?.time_zone).toBe('string');
  });

  it('says when the installation is already configured', async () => {
    server.use(http.get('*/api/v1/setup', () => HttpResponse.json({ available: false })));
    renderApp('/setup');
    expect(await screen.findByText(/ya está configurada/)).toBeInTheDocument();
    expect(screen.queryByLabelText('Código de instalación')).not.toBeInTheDocument();
  });
});
