import { getGetMeMockHandler, getLogoutMockHandler } from '@omni/api-client/msw';
import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { setLocale } from '@/shared/i18n';
import { setNarrowScreen } from '@/test/browser-apis';
import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'dev@omni.local',
  display_name: 'Dev',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';

const oneCompany = http.get('*/api/v1/me/tenants', () =>
  HttpResponse.json({
    items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
    active_tenant_id: ACME,
  }),
);
const noCompany = http.get('*/api/v1/me/tenants', () => HttpResponse.json({ items: [], active_tenant_id: null }));

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function signedIn(tenants = oneCompany) {
  server.use(getGetMeMockHandler(ME), tenants);
}

const mainNav = () => screen.findByRole('navigation', { name: 'Principal' });
const inbox = () => screen.findByRole('heading', { name: 'Bandeja' });

describe('shell (spec 0006 §9)', () => {
  it('shows the empty inbox with the current entry marked', async () => {
    signedIn();
    server.use(
      realtimeHandler,
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [] })),
    );
    renderApp('/');
    expect(await inbox()).toBeInTheDocument();
    expect(await screen.findByText('Aún no hay conversaciones')).toBeInTheDocument();
    const nav = await mainNav();
    await waitFor(() => expect(within(nav).getByRole('link', { name: 'Ajustes' })).toBeInTheDocument());
    expect(within(nav).getByRole('link', { name: 'Bandeja' })).toHaveAttribute('aria-current', 'page');
    // The settings live in their own column (spec 0057 §4), not under the inbox.
    expect(within(nav).queryByRole('link', { name: 'Miembros' })).not.toBeInTheDocument();
    expect(document.title).toBe('Bandeja · omni');
  });

  it('opens the settings with their pages in groups (spec 0087)', async () => {
    signedIn();
    server.use(http.get('*/api/v1/tenant', () => HttpResponse.json({ id: ACME, name: 'Acme' })));
    renderApp('/');
    await inbox();
    const user = userEvent.setup();
    const nav = await mainNav();
    await user.click(await within(nav).findByRole('link', { name: 'Ajustes' }));
    expect(await within(nav).findByRole('link', { name: 'General' })).toHaveAttribute('aria-current', 'page');
    expect(within(nav).getByRole('link', { name: 'Roles' })).toBeInTheDocument();
    expect(within(nav).getByText('Equipo')).toBeInTheDocument();
    // The rules moved to Automatización e IA.
    expect(within(nav).queryByRole('link', { name: 'Reglas' })).not.toBeInTheDocument();
    await user.click(within(nav).getByRole('link', { name: 'Automatización e IA' }));
    expect(await within(nav).findByRole('link', { name: 'Reglas' })).toHaveAttribute('aria-current', 'page');
  });

  it('opens the search box with Ctrl K and goes to a page (spec 0087)', async () => {
    signedIn();
    renderApp('/settings/profile');
    await screen.findByRole('heading', { name: 'Tu cuenta', level: 1 });
    const user = userEvent.setup();
    await user.keyboard('{Control>}k{/Control}');
    const box = await screen.findByRole('combobox', { name: 'Buscar o ir a una página' });
    await user.type(box, 'miembros');
    expect(screen.getByRole('option', { name: /Miembros/ })).toHaveAttribute('aria-selected', 'true');
  });

  it('with one company shows it without a dropdown', async () => {
    signedIn();
    renderApp('/');
    expect(await screen.findByText('Acme')).toBeInTheDocument();
    expect(screen.getByText('Administrador/a')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Acme/ })).not.toBeInTheDocument();
  });

  it('without a company shows no company entries', async () => {
    signedIn(noCompany);
    renderApp('/settings/profile');
    const nav = await mainNav();
    expect(await within(nav).findByRole('link', { name: 'Perfil' })).toBeInTheDocument();
    for (const name of ['Bandeja', 'Empresa', 'Miembros']) {
      expect(within(nav).queryByRole('link', { name })).not.toBeInTheDocument();
    }
  });

  it('without a company goes from /welcome to the profile and back', async () => {
    signedIn(noCompany);
    const { router } = renderApp('/welcome');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('link', { name: 'Perfil' }));
    await user.click(within(await mainNav()).getByRole('link', { name: 'Inicio' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/welcome'));
  });

  it('skips to the content', async () => {
    signedIn();
    renderApp('/');
    await inbox();
    const user = userEvent.setup();
    await user.tab();
    expect(screen.getByRole('link', { name: 'Saltar al contenido' })).toHaveFocus();
    await user.keyboard('{Enter}');
    expect(screen.getByRole('main')).toHaveFocus();
  });

  it('remembers the collapsed menu on the device, without cookie or Ctrl+B', async () => {
    signedIn();
    renderApp('/');
    await inbox();
    const user = userEvent.setup();
    const trigger = screen.getByRole('button', { name: 'Mostrar u ocultar el menú' });
    await user.keyboard('{Control>}b{/Control}');
    expect(trigger).toHaveAttribute('aria-expanded', 'true');

    await user.click(trigger);
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(localStorage.getItem('omni.sidebar')).toBe('collapsed');
    expect(document.cookie).not.toContain('sidebar');
  });

  it('follows the menu preference of another tab, and narrowing the window keeps it', async () => {
    signedIn();
    renderApp('/');
    await inbox();
    const trigger = screen.getByRole('button', { name: 'Mostrar u ocultar el menú' });
    act(() => {
      localStorage.setItem('omni.sidebar', 'collapsed');
      window.dispatchEvent(new StorageEvent('storage', { key: 'omni.sidebar' }));
    });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');

    act(() => setNarrowScreen(true));
    act(() => setNarrowScreen(false));
    expect(localStorage.getItem('omni.sidebar')).toBe('collapsed');
  });

  it('on a narrow screen is a drawer: unreachable when closed, closed by Esc and by navigating', async () => {
    setNarrowScreen(true);
    signedIn();
    const { router } = renderApp('/');
    await inbox();
    expect(screen.queryByRole('link', { name: 'Ajustes' })).not.toBeInTheDocument();

    const user = userEvent.setup();
    const trigger = await screen.findByRole('button', { name: 'Más' });
    await user.click(trigger);
    expect(await screen.findByRole('dialog', { name: 'Menú' })).toContainElement(document.activeElement as HTMLElement);
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(trigger).toHaveFocus());

    await user.click(trigger);
    await user.click(await screen.findByRole('link', { name: 'Ajustes' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(router.state.location.pathname).toBe('/settings/general');
  });
});

describe('user menu', () => {
  it('shows who is signed in, changes the language without reloading and logs out', async () => {
    let locale = 'es';
    let session = true;
    server.use(
      oneCompany,
      http.get('*/api/v1/me', () =>
        session
          ? HttpResponse.json({ ...ME, locale })
          : HttpResponse.json({ type: 'about:blank', title: 'x', status: 401 }, { status: 401 }),
      ),
      http.patch('*/api/v1/me', async ({ request }) => {
        locale = ((await request.json()) as { locale: string }).locale;
        return HttpResponse.json({ ...ME, locale });
      }),
      getLogoutMockHandler(() => {
        session = false;
      }),
    );
    const { router } = renderApp('/');
    await inbox();
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: /Dev/ }));
    expect(screen.getByRole('menu')).toHaveTextContent('dev@omni.local');
    await user.click(screen.getByRole('menuitemradio', { name: 'English' }));
    expect(await screen.findByRole('heading', { name: 'Inbox' })).toBeInTheDocument();
    await waitFor(() => expect(locale).toBe('en'));

    await user.click(screen.getByRole('button', { name: /Dev/ }));
    await user.click(screen.getByRole('menuitem', { name: 'Log out' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'));
  });

  it('says next to it when the language could not be saved', async () => {
    signedIn();
    server.use(http.patch('*/api/v1/me', () => HttpResponse.error()));
    renderApp('/');
    await inbox();
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: /Dev/ }));
    await user.click(screen.getByRole('menuitemradio', { name: 'English' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('No se pudo guardar el idioma');
  });
});

describe('unknown routes and load failures', () => {
  it.each([
    ['es', 'Página no encontrada', 'Ir al inicio'],
    ['en', 'Page not found', 'Go to the start'],
  ] as const)('translates the unknown route (%s)', async (locale, title, home) => {
    await setLocale(locale);
    server.use(http.get('*/api/v1/me', () => new HttpResponse(null, { status: 401 })));
    renderApp('/nope');
    expect(await screen.findByRole('heading', { name: title })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: home })).toHaveAttribute('href', '/');
  });

  it.each([
    ['a 503', () => new HttpResponse(null, { status: 503 })],
    ['a network failure', () => HttpResponse.error()],
    ['a 200 with an unexpected body', () => HttpResponse.json({})],
  ])('after %s offers a retry that recovers', async (_name, failure) => {
    server.use(http.get('*/api/v1/me', failure), oneCompany);
    renderApp('/');
    const retry = await screen.findByRole('button', { name: 'Reintentar' }, { timeout: 5000 });
    expect(screen.getByRole('heading', { name: 'No se pudo cargar la página' })).toBeInTheDocument();

    server.use(getGetMeMockHandler(ME));
    await userEvent.setup().click(retry);
    expect(await inbox()).toBeInTheDocument();
  });
});
