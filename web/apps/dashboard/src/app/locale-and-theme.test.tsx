// Language and theme across the access pages (spec 0006 §4, §6 and plan §4).
import { getListMyTenantsMockHandler, getLogoutMockHandler } from '@omni/api-client/msw';
import { onlineManager } from '@tanstack/react-query';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { delay, HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'dev@omni.local',
  display_name: 'Dev',
  locale: 'es' as 'es' | 'en',
  time_zone: 'UTC',
  email_verified: true,
};
const USER_KEY = ['identity', 'current-user'];

const server = setupServer(getListMyTenantsMockHandler({ items: [], active_tenant_id: null }));
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => {
  server.resetHandlers();
  onlineManager.setOnline(true);
});
afterAll(() => server.close());

const unauthorized = () =>
  HttpResponse.json(
    { type: 'about:blank', title: 'x', status: 401, code: 'unauthorized', instance: '/x', request_id: 'r' },
    { status: 401, headers: { 'Content-Type': 'application/problem+json' } },
  );

interface Backend {
  /** The account's language, or null without a session. */
  locale: 'es' | 'en' | null;
  patches: string[];
}

/** /me like the backend: it remembers the saved language. `respond` may delay or fail a save. */
function backend(locale: Backend['locale'], respond?: (n: number) => Promise<Response | undefined>): Backend {
  const state: Backend = { locale, patches: [] };
  server.use(
    http.get('*/api/v1/me', () => (state.locale ? HttpResponse.json({ ...ME, locale: state.locale }) : unauthorized())),
    http.patch('*/api/v1/me', async ({ request }) => {
      const { locale: wanted } = (await request.json()) as { locale: 'es' | 'en' };
      state.patches.push(wanted);
      const failure = await respond?.(state.patches.length);
      if (failure) return failure;
      state.locale = wanted;
      return HttpResponse.json({ ...ME, locale: wanted });
    }),
  );
  return state;
}

const lang = () => document.documentElement.lang;

/** The selector, once the app knows whether there is a session. */
async function ready(name: 'Idioma' | 'Language' | 'Tema') {
  const trigger = await screen.findByRole('button', { name });
  await waitFor(() => expect(trigger).toBeEnabled());
  return trigger;
}

async function choose(menu: 'Idioma' | 'Language' | 'Tema', option: string) {
  const user = userEvent.setup();
  await user.click(await ready(menu));
  await user.click(await screen.findByRole('menuitemradio', { name: option }));
}

describe('without a session', () => {
  it('changes the language on this device only', async () => {
    const server_ = backend(null);
    renderApp('/login');
    await choose('Idioma', 'English');
    expect(await screen.findByRole('button', { name: 'Language' })).toBeInTheDocument();
    expect(lang()).toBe('en');
    expect(localStorage.getItem('omni.locale')).toBe('en');
    expect(server_.patches).toEqual([]);
  });

  it('follows the language chosen in another tab', async () => {
    backend(null);
    renderApp('/login');
    await ready('Idioma');
    localStorage.setItem('omni.locale', 'en');
    window.dispatchEvent(new StorageEvent('storage', { key: 'omni.locale' }));
    expect(await screen.findByRole('button', { name: 'Language' })).toBeInTheDocument();
  });

  it('offers the theme on the access pages', async () => {
    backend(null);
    renderApp('/login');
    await choose('Tema', 'Oscuro');
    expect(document.documentElement).toHaveClass('dark');
    expect(localStorage.getItem('omni.theme')).toBe('dark');
  });
});

describe('logging in', () => {
  it('is not undone by the anonymous GET /me of the language selector still on its way', async () => {
    let calls = 0;
    let signedIn = false;
    server.use(
      http.get('*/api/v1/me', async () => {
        calls += 1;
        if (signedIn) return HttpResponse.json(ME);
        if (calls > 1) await delay(300);
        return unauthorized();
      }),
      http.post('*/api/v1/auth/login', () => {
        signedIn = true;
        return HttpResponse.json(ME);
      }),
    );
    const { queryClient } = renderApp('/login');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Email'), 'dev@omni.local');
    await waitFor(() => expect(calls).toBe(2));
    await user.type(screen.getByLabelText('Contraseña'), 'omni-dev-password{Enter}');
    await delay(400);
    expect(queryClient.getQueryData(USER_KEY)).toMatchObject({ id: ME.id });
  });
});

describe('with a session', () => {
  it("shows the account's language over the device's and remembers it", async () => {
    localStorage.setItem('omni.locale', 'es');
    backend('en');
    renderApp('/welcome');
    expect(await screen.findByRole('button', { name: 'Language' })).toBeInTheDocument();
    expect(localStorage.getItem('omni.locale')).toBe('en');
  });

  it('saves the change in the account', async () => {
    const api = backend('es');
    const { queryClient } = renderApp('/welcome');
    await choose('Idioma', 'English');
    expect(lang()).toBe('en');
    await waitFor(() => expect(queryClient.getQueryData(USER_KEY)).toMatchObject({ locale: 'en' }));
    expect(api.patches).toEqual(['en']);
  });

  it('saves it too from a public page', async () => {
    const api = backend('es');
    renderApp('/reset-password?token=abc');
    await choose('Idioma', 'English');
    await waitFor(() => expect(api.patches).toEqual(['en']));
  });

  it('does not let another tab change the language of the account', async () => {
    backend('es');
    renderApp('/welcome');
    await ready('Idioma');
    localStorage.setItem('omni.locale', 'en');
    window.dispatchEvent(new StorageEvent('storage', { key: 'omni.locale' }));
    expect(lang()).toBe('es');
  });

  it.each([
    ['the server fails', true, () => new HttpResponse(null, { status: 500 })],
    ['there is no connection', false, () => HttpResponse.error()],
  ])('goes back and says so when %s', async (_name, online, failure) => {
    backend('es', async () => failure());
    renderApp('/welcome');
    await ready('Idioma');
    onlineManager.setOnline(online);
    await choose('Idioma', 'English');
    expect(await screen.findByText('No se pudo guardar el idioma. Inténtalo de nuevo.')).toBeInTheDocument();
    expect(lang()).toBe('es');
    expect(localStorage.getItem('omni.locale')).toBe('es');
  });

  it('ends in the last language chosen, even with a slow first answer', async () => {
    const api = backend('es', async (n) => {
      if (n === 1) await delay(100);
      return undefined;
    });
    const { queryClient } = renderApp('/welcome');
    await choose('Idioma', 'English');
    await choose('Language', 'Español');
    expect(lang()).toBe('es');
    await waitFor(() => expect(queryClient.isMutating()).toBe(0));
    expect(api.patches).toEqual(['en', 'es']);
    expect(lang()).toBe('es');
    expect(queryClient.getQueryData(USER_KEY)).toMatchObject({ locale: 'es' });
  });

  it('is not reverted by a slow GET /me that started before', async () => {
    backend('es');
    const { queryClient } = renderApp('/welcome');
    await ready('Idioma');
    await waitFor(() => expect(queryClient.isFetching()).toBe(0));
    let answered = false;
    server.use(
      http.get('*/api/v1/me', async () => {
        await delay(100);
        answered = true;
        return HttpResponse.json({ ...ME, locale: 'es' });
      }),
    );
    void queryClient.refetchQueries({ queryKey: USER_KEY });
    await choose('Idioma', 'English');
    await waitFor(() => expect(answered).toBe(true));
    await delay(20);
    expect(lang()).toBe('en');
    expect(queryClient.getQueryData(USER_KEY)).toMatchObject({ locale: 'en' });
  });

  it('does not bring the person back when they log out while it saves', async () => {
    const api = backend('es', async () => {
      await delay(100);
      return undefined;
    });
    server.use(
      getLogoutMockHandler(() => {
        api.locale = null;
      }),
    );
    const { router, queryClient } = renderApp('/welcome');
    await choose('Idioma', 'English');
    await userEvent.click(screen.getByRole('button', { name: 'Log out' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/login'));
    await delay(150);
    expect(queryClient.getQueryData(USER_KEY) ?? null).toBeNull();
    expect(router.state.location.pathname).toBe('/login');
    // The login keeps the last language shown (spec 0006 §5.1).
    expect(lang()).toBe('en');
  });
});
