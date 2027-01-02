import {
  getChangePasswordMockHandler,
  getGetMeMockHandler,
  getListMyTenantsMockHandler,
  getUpdateMeMockHandler,
} from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';

import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'dev@omni.local',
  display_name: 'Dev',
  locale: 'es' as const,
  time_zone: 'Europe/Madrid',
  email_verified: true,
};

const FIREFOX = 'Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0';
const CHROME_MAC = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/537.36 Chrome/140.0 Safari/537.36';

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r', ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

/** A small in-memory backend for the sessions endpoints. */
function sessionsBackend() {
  let sessions = [
    {
      id: 's-me',
      user_agent: FIREFOX,
      created_at: '2026-12-01T10:00:00Z',
      last_seen_at: '2026-12-06T10:00:00Z',
      current: true,
    },
    {
      id: 's-mac',
      user_agent: CHROME_MAC,
      created_at: '2026-12-02T10:00:00Z',
      last_seen_at: '2026-12-05T10:00:00Z',
      current: false,
    },
    { id: 's-old', created_at: '2026-11-20T10:00:00Z', last_seen_at: '2026-11-21T10:00:00Z', current: false },
  ];
  const revoked: string[] = [];
  server.use(
    http.get('*/api/v1/me/sessions', () => HttpResponse.json({ items: sessions })),
    http.delete('*/api/v1/me/sessions/:id', ({ params }) => {
      revoked.push(String(params.id));
      sessions = sessions.filter((s) => s.id !== params.id);
      return new HttpResponse(null, { status: 204 });
    }),
    http.post('*/api/v1/me/sessions/revoke-others', () => {
      revoked.push('others');
      sessions = sessions.filter((s) => s.current);
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return revoked;
}

// Since spec 0004 the home page needs an active company.
const server = setupServer(
  getListMyTenantsMockHandler({
    items: [{ id: '0193a6a4-0000-7000-8000-00000000ac00', name: 'Acme', role: 'admin', last_used_at: null }],
    active_tenant_id: '0193a6a4-0000-7000-8000-00000000ac00',
  }),
);
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
beforeEach(() => server.use(getGetMeMockHandler(ME)));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('/settings/profile', () => {
  it('is reachable from the navigation and saves the profile', async () => {
    sessionsBackend();
    let body: unknown;
    server.use(
      getUpdateMeMockHandler(async ({ request }) => {
        body = await request.json();
        return { ...ME, display_name: 'Dev Ops', time_zone: 'America/Bogota' };
      }),
    );
    renderApp('/');
    const user = userEvent.setup();
    // From the person's menu (spec 0057 §4).
    await user.click(await screen.findByRole('button', { name: /Dev/ }));
    await user.click(await screen.findByRole('menuitem', { name: 'Perfil' }));

    const name = await screen.findByLabelText('Nombre');
    expect(name).toHaveValue('Dev');
    expect(screen.getByRole('combobox', { name: 'Zona horaria' })).toHaveTextContent('Europe/Madrid');
    await user.clear(name);
    await user.type(name, 'Dev Ops');
    await user.click(screen.getByRole('combobox', { name: 'Zona horaria' }));
    await user.click(await screen.findByRole('option', { name: 'America/Bogota' }));
    await user.click(screen.getByRole('button', { name: 'Guardar perfil' }));

    expect(await screen.findByText('Guardado.')).toBeInTheDocument();
    // Only what was touched.
    expect(body).toEqual({ display_name: 'Dev Ops', time_zone: 'America/Bogota' });
  });

  it('does not undo a language chosen from the menu while the profile is being saved', async () => {
    sessionsBackend();
    let saved = { ...ME } as Omit<typeof ME, 'locale'> & { locale: 'es' | 'en' };
    const bodies: unknown[] = [];
    let release = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get('*/api/v1/me', () => HttpResponse.json(saved)),
      http.patch('*/api/v1/me', async ({ request }) => {
        const body = (await request.json()) as Partial<typeof saved>;
        bodies.push(body);
        if (body.display_name) await gate;
        saved = { ...saved, ...body };
        return HttpResponse.json(saved);
      }),
    );
    renderApp('/settings/profile');
    const user = userEvent.setup();
    const name = await screen.findByLabelText('Nombre');
    expect(screen.getByRole('button', { name: 'Guardar perfil' })).toBeDisabled();
    await user.type(name, ' Ops');
    await user.click(screen.getByRole('button', { name: 'Guardar perfil' }));
    await user.click(screen.getByRole('button', { name: /Dev/ }));
    await user.click(screen.getByRole('menuitemradio', { name: 'English' }));
    release();

    await waitFor(() => expect(bodies).toEqual([{ display_name: 'Dev Ops' }, { locale: 'en' }]));
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Language' })).toHaveTextContent('English'));
    expect(screen.getByRole('heading', { name: 'Your account' })).toBeInTheDocument();

    // Saving again sends only the name: the language of the menu stays.
    await user.type(screen.getByLabelText('Name'), '!');
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    await waitFor(() => expect(bodies[2]).toEqual({ display_name: 'Dev Ops!' }));
    expect(saved.locale).toBe('en');
  });

  it('shows a wrong current password next to its field', async () => {
    sessionsBackend();
    server.use(
      http.post('*/api/v1/me/password', () =>
        problem(422, 'validation_failed', { errors: [{ field: 'current_password', code: 'invalid_password' }] }),
      ),
    );
    renderApp('/settings/profile');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Contraseña actual'), 'not-my-password');
    await user.type(screen.getByLabelText('Contraseña nueva'), 'brand-new-password');
    await user.click(screen.getByRole('button', { name: 'Cambiar contraseña' }));
    expect(await screen.findByText('La contraseña no es correcta.')).toBeInTheDocument();
    expect(screen.getByLabelText('Contraseña actual')).toHaveAttribute('aria-invalid', 'true');
  });

  it('changes the password and says the other sessions were closed', async () => {
    sessionsBackend();
    let body: unknown;
    server.use(
      getChangePasswordMockHandler(async ({ request }) => {
        body = await request.json();
      }),
    );
    renderApp('/settings/profile');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Contraseña actual'), 'omni-dev-password');
    await user.type(screen.getByLabelText('Contraseña nueva'), 'brand-new-password');
    await user.click(screen.getByRole('button', { name: 'Cambiar contraseña' }));
    expect(await screen.findByText(/Hemos cerrado tus otras sesiones/)).toBeInTheDocument();
    expect(body).toEqual({ current_password: 'omni-dev-password', new_password: 'brand-new-password' });
    expect(screen.getByLabelText('Contraseña actual')).toHaveValue('');
  });

  it('lists sessions with this browser first and closes one or the others', async () => {
    const revoked = sessionsBackend();
    renderApp('/settings/profile');
    const list = await screen.findByRole('list', { name: 'Sesiones activas' });
    const items = await within(list).findAllByRole('listitem');
    expect(items.map((li) => li.textContent)).toEqual([
      expect.stringMatching(/^Firefox en LinuxEste navegador/),
      expect.stringMatching(/^Chrome en macOS/),
      expect.stringMatching(/^Dispositivo desconocido/),
    ]);

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Cerrar la sesión de Chrome en macOS' }));
    await waitFor(() => expect(within(list).getAllByRole('listitem')).toHaveLength(2));
    await user.click(screen.getByRole('button', { name: 'Cerrar las demás sesiones' }));
    await waitFor(() => expect(within(list).getAllByRole('listitem')).toHaveLength(1));
    expect(screen.queryByRole('button', { name: 'Cerrar las demás sesiones' })).not.toBeInTheDocument();
    expect(revoked).toEqual(['s-mac', 'others']);
  });

  it('closing this browser session is a logout', async () => {
    const revoked = sessionsBackend();
    const { router } = renderApp('/settings/profile');
    const list = await screen.findByRole('list', { name: 'Sesiones activas' });
    await waitFor(() => expect(within(list).getAllByRole('listitem')).toHaveLength(3));
    // /me answers 401 only once the session is closed, as the server does. Switched before the
    // click, a read of the user the page makes meanwhile already saw no session and left the page.
    server.use(
      http.delete('*/api/v1/me/sessions/:id', ({ params }) => {
        revoked.push(String(params.id));
        server.use(http.get('*/api/v1/me', () => problem(401, 'unauthorized')));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    // Looked up right before the click, so a re-render of the list cannot leave a stale node.
    await user.click(screen.getByRole('button', { name: 'Cerrar esta sesión' }));
    // Each step waits on its own, so a failure says whether the close or the navigation failed.
    await waitFor(() => expect(revoked).toEqual(['s-me']));
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'), { timeout: 5000 });
    expect(await screen.findByRole('heading', { name: 'Iniciar sesión' })).toBeInTheDocument();
  });

  it('goes to /login?expired=1 when the session ended elsewhere', async () => {
    // The session is revoked from another browser after the page loaded the user.
    server.use(
      http.get('*/api/v1/me/sessions', () => {
        server.use(http.get('*/api/v1/me', () => problem(401, 'unauthorized')));
        return problem(401, 'unauthorized');
      }),
    );
    const { router } = renderApp('/settings/profile');
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'));
    expect(router.state.location.search).toEqual({ expired: 1 });
  });
});
