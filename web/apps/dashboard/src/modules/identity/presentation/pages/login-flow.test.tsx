import {
  getGetMeMockHandler,
  getListMyTenantsMockHandler,
  getLoginMockHandler,
  getLogoutMockHandler,
} from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { UnauthenticatedError } from '@/modules/identity';
import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'dev@omni.local',
  display_name: 'Dev',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};

// Since spec 0004 the home page needs an active company.
const server = setupServer(
  getListMyTenantsMockHandler({
    items: [{ id: '0193a6a4-0000-7000-8000-00000000ac00', name: 'Acme', role: 'admin', last_used_at: null }],
    active_tenant_id: '0193a6a4-0000-7000-8000-00000000ac00',
  }),
);
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => {
  server.resetHandlers();
  // biome-ignore lint/suspicious/noDocumentCookie: tests play the backend setting the CSRF cookie.
  document.cookie = 'omni_csrf=; max-age=0';
});
afterAll(() => server.close());

function problem(status: number, code: string, headers: Record<string, string> = {}) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json', ...headers } },
  );
}

/** GET /me answers 401 until a login succeeds, then the user (like the real cookie would). */
function sessionBackend() {
  let signedIn = false;
  server.use(
    http.get('*/api/v1/me', () => (signedIn ? HttpResponse.json(ME) : problem(401, 'unauthorized'))),
    getLoginMockHandler(() => {
      signedIn = true;
      return ME;
    }),
  );
}

async function fillLogin(email = 'dev@omni.local', password = 'omni-dev-password') {
  const user = userEvent.setup();
  await user.type(await screen.findByLabelText('Email'), email);
  await user.type(screen.getByLabelText('Contraseña'), password);
  await user.keyboard('{Enter}');
  return user;
}

describe('guard and login', () => {
  it('sends a visitor without session to /login and back to where they were going', async () => {
    sessionBackend();
    const { router } = renderApp('/');
    expect(await screen.findByRole('heading', { name: 'Iniciar sesión' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/login');
    expect(router.state.location.search).toEqual({ redirect: '/' });
    // Focus starts on the first field (spec §9).
    expect(screen.getByLabelText('Email')).toHaveFocus();

    await fillLogin();
    expect(await screen.findByRole('heading', { name: 'Bandeja' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/');
  });

  it('ignores an external ?redirect= after login', async () => {
    sessionBackend();
    const { router } = renderApp('/login?redirect=%22https%3A%2F%2Fevil.example%22');
    await fillLogin();
    expect(await screen.findByRole('heading', { name: 'Bandeja' })).toBeInTheDocument();
    expect(router.state.location.href).toBe('/');
  });

  it('sends a signed-in user away from /login', async () => {
    server.use(getGetMeMockHandler(ME));
    const { router } = renderApp('/login');
    expect(await screen.findByRole('heading', { name: 'Bandeja' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/');
  });

  it('says the session ended with ?expired=1', async () => {
    sessionBackend();
    renderApp('/login?expired=1');
    expect(await screen.findByText('Tu sesión terminó. Vuelve a iniciar sesión.')).toBeInTheDocument();
  });

  it.each([
    ['wrong credentials', problem(401, 'invalid_credentials'), 'El email o la contraseña no son correctos.'],
    ['unconfirmed email', problem(403, 'email_not_verified'), 'Confirma tu email antes de iniciar sesión.'],
    [
      'too many attempts',
      problem(429, 'rate_limited', { 'Retry-After': '90' }),
      'Demasiados intentos. Vuelve a intentarlo en 2 minutos.',
    ],
    ['network failure', HttpResponse.error(), 'Sin conexión. Revisa tu red e inténtalo de nuevo.'],
  ])('shows %s', async (_name, response, message) => {
    server.use(
      http.get('*/api/v1/me', () => problem(401, 'unauthorized')),
      http.post('*/api/v1/auth/login', () => response),
    );
    const { router } = renderApp('/login');
    await fillLogin();
    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/login');
    expect(screen.getByRole('button', { name: 'Entrar' })).toBeEnabled();
  });

  it('validates the fields before calling the backend', async () => {
    sessionBackend();
    renderApp('/login');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Entrar' }));
    expect(await screen.findByText('Escribe tu email.')).toBeInTheDocument();
    expect(screen.getByLabelText('Email')).toHaveAttribute('aria-describedby', 'login-email-error');
  });
});

describe('logout and expired sessions', () => {
  it('logs out with the CSRF header and returns to /login', async () => {
    let signedIn = true;
    let csrf: string | null = null;
    server.use(
      http.get('*/api/v1/me', () => (signedIn ? HttpResponse.json(ME) : problem(401, 'unauthorized'))),
      getLogoutMockHandler(({ request }) => {
        csrf = request.headers.get('X-CSRF-Token');
        signedIn = false;
      }),
    );
    // biome-ignore lint/suspicious/noDocumentCookie: the backend sets this cookie at login.
    document.cookie = 'omni_csrf=tok';
    const { router } = renderApp('/');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: /Dev/ }));
    await user.click(screen.getByRole('menuitem', { name: 'Cerrar sesión' }));
    expect(await screen.findByRole('heading', { name: 'Iniciar sesión' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/login');
    expect(csrf).toBe('tok');
  });

  it('goes to /login?expired=1 when a protected request answers 401', async () => {
    server.use(getGetMeMockHandler(ME));
    const { router, queryClient } = renderApp('/');
    expect(await screen.findByRole('heading', { name: 'Bandeja' })).toBeInTheDocument();

    server.use(http.get('*/api/v1/me', () => problem(401, 'unauthorized')));
    // A protected call (sessions, profile…) whose adapter throws UnauthenticatedError.
    void queryClient
      .fetchQuery({
        queryKey: ['test', 'protected'],
        queryFn: () => Promise.reject(new UnauthenticatedError()),
      })
      .catch(() => {});
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'));
    expect(router.state.location.search).toEqual({ expired: 1 });
    expect(await screen.findByText('Tu sesión terminó. Vuelve a iniciar sesión.')).toBeInTheDocument();
  });
});
