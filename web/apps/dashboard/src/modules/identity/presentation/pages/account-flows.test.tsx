import {
  getForgotPasswordMockHandler,
  getResendVerificationMockHandler,
  getResetPasswordMockHandler,
  getSignupMockHandler,
  getVerifyEmailMockHandler,
} from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';

import { renderApp } from '@/test/render-app';

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
// Nobody is signed in on these pages.
beforeEach(() => server.use(http.get('*/api/v1/me', () => problem(401, 'unauthorized'))));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r', ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

const accepted = { status: 'accepted' as const };

describe('signup', () => {
  async function fill(password = 'a-long-enough-password') {
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Email'), 'ana@example.com');
    await user.type(screen.getByLabelText('Nombre'), 'Ana');
    await user.type(screen.getByLabelText('Contraseña'), password);
    await user.keyboard('{Enter}');
  }

  it('sends the browser time zone and asks to check the email', async () => {
    let body: unknown;
    server.use(
      getSignupMockHandler(async ({ request }) => {
        body = await request.json();
        return accepted;
      }),
    );
    renderApp('/signup');
    expect(await screen.findByText(/Mínimo 10 caracteres/)).toBeInTheDocument();
    await fill();
    expect(await screen.findByRole('heading', { name: 'Revisa tu correo' })).toBeInTheDocument();
    expect(body).toEqual({
      email: 'ana@example.com',
      display_name: 'Ana',
      password: 'a-long-enough-password',
      time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    });
  });

  it('checks the length before calling the backend', async () => {
    renderApp('/signup');
    await fill('short');
    expect(await screen.findByText('Mínimo 10 caracteres.')).toBeInTheDocument();
  });

  it('shows backend field errors next to their field', async () => {
    server.use(
      http.post('*/api/v1/auth/signup', () =>
        problem(422, 'validation_failed', { errors: [{ field: 'password', code: 'password_too_common' }] }),
      ),
    );
    renderApp('/signup');
    await fill();
    expect(await screen.findByText('Es una contraseña demasiado común. Elige otra.')).toBeInTheDocument();
    expect(screen.getByLabelText('Contraseña')).toHaveAttribute('aria-invalid', 'true');
  });

  it('says when sign-up is disabled', async () => {
    server.use(http.post('*/api/v1/auth/signup', () => problem(403, 'signup_disabled')));
    renderApp('/signup');
    await fill();
    expect(await screen.findByText(/El registro está desactivado/)).toBeInTheDocument();
  });
});

describe('verify email', () => {
  it('confirms on open and removes the token from the URL', async () => {
    let sent: unknown;
    server.use(
      getVerifyEmailMockHandler(async ({ request }) => {
        sent = await request.json();
      }),
    );
    const { router } = renderApp('/verify-email?token=tok-123');
    expect(await screen.findByRole('heading', { name: 'Email confirmado' })).toBeInTheDocument();
    expect(sent).toEqual({ token: 'tok-123' });
    expect(router.state.location.search).toEqual({});
    expect(router.state.location.href).not.toContain('tok-123');
  });

  it('offers a new link when the token is invalid', async () => {
    let resentTo: unknown;
    server.use(
      http.post('*/api/v1/auth/email-verification', () => problem(400, 'invalid_token')),
      getResendVerificationMockHandler(async ({ request }) => {
        resentTo = await request.json();
        return accepted;
      }),
    );
    renderApp('/verify-email?token=used');
    expect(await screen.findByRole('heading', { name: 'Enlace no válido' })).toBeInTheDocument();
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Email'), 'ana@example.com');
    await user.click(screen.getByRole('button', { name: 'Enviar un enlace nuevo' }));
    expect(await screen.findByText(/te llegará un correo nuevo/)).toBeInTheDocument();
    expect(resentTo).toEqual({ email: 'ana@example.com' });
  });
});

describe('login with an unconfirmed email', () => {
  it('resends the confirmation from the login page', async () => {
    let resentTo: unknown;
    server.use(
      http.post('*/api/v1/auth/login', () => problem(403, 'email_not_verified')),
      getResendVerificationMockHandler(async ({ request }) => {
        resentTo = await request.json();
        return accepted;
      }),
    );
    renderApp('/login');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Email'), 'ana@example.com');
    await user.type(screen.getByLabelText('Contraseña'), 'whatever-password');
    await user.keyboard('{Enter}');
    await user.click(await screen.findByRole('button', { name: 'Reenviar el correo de confirmación' }));
    expect(await screen.findByText(/te llegará un correo nuevo/)).toBeInTheDocument();
    expect(resentTo).toEqual({ email: 'ana@example.com' });
  });
});

describe('forgot and reset password', () => {
  it('answers the same for any email', async () => {
    server.use(getForgotPasswordMockHandler(accepted));
    renderApp('/forgot-password');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Email'), 'nobody@example.com');
    await user.keyboard('{Enter}');
    expect(await screen.findByText(/Si existe una cuenta con ese email/)).toBeInTheDocument();
  });

  it('removes the token from the URL on open and sends it with the new password', async () => {
    let sent: unknown;
    server.use(
      getResetPasswordMockHandler(async ({ request }) => {
        sent = await request.json();
      }),
    );
    const { router } = renderApp('/reset-password?token=reset-tok');
    const input = await screen.findByLabelText('Contraseña nueva');
    await waitFor(() => expect(router.state.location.href).not.toContain('reset-tok'));
    const user = userEvent.setup();
    await user.type(input, 'brand-new-password');
    await user.keyboard('{Enter}');
    expect(await screen.findByRole('heading', { name: 'Contraseña cambiada' })).toBeInTheDocument();
    expect(sent).toEqual({ token: 'reset-tok', password: 'brand-new-password' });
  });

  it('with a session open, forgets it: the login does not say the session ended', async () => {
    let signedIn = true;
    server.use(
      http.get('*/api/v1/me', () =>
        signedIn
          ? HttpResponse.json({
              id: '0193a6a4-0000-7000-8000-000000000001',
              email: 'dev@omni.local',
              display_name: 'Dev',
              locale: 'es',
              time_zone: 'UTC',
              email_verified: true,
            })
          : problem(401, 'unauthorized'),
      ),
      http.post('*/api/v1/auth/password/reset', () => {
        signedIn = false; // the backend closes every session
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { router } = renderApp('/reset-password?token=abc');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Contraseña nueva'), 'brand-new-password');
    await user.click(screen.getByRole('button', { name: 'Guardar contraseña' }));
    await screen.findByRole('heading', { name: 'Contraseña cambiada' });
    await user.click(screen.getByRole('link', { name: 'Iniciar sesión' }));
    expect(await screen.findByRole('heading', { name: 'Iniciar sesión' })).toBeInTheDocument();
    expect(router.state.location.href).toBe('/login');
  });

  it('links to a new request when the link is invalid', async () => {
    server.use(http.post('*/api/v1/auth/password/reset', () => problem(400, 'invalid_token')));
    renderApp('/reset-password?token=old');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Contraseña nueva'), 'brand-new-password');
    await user.keyboard('{Enter}');
    expect(await screen.findByRole('link', { name: 'Pedir un enlace nuevo' })).toHaveAttribute(
      'href',
      '/forgot-password',
    );
  });

  it('treats a missing token as an invalid link', async () => {
    renderApp('/reset-password');
    expect(await screen.findByRole('heading', { name: 'Enlace no válido' })).toBeInTheDocument();
  });
});
