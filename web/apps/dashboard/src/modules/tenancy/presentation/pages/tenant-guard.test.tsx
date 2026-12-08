import { getCreateTenantMockHandler, getGetMeMockHandler, getSetActiveTenantMockHandler } from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';

import { createQueryClient } from '@/app/query-client';
import { NoActiveTenantError } from '@/modules/tenancy';
import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'dev@omni.local',
  display_name: 'Dev',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = { id: '0193a6a4-0000-7000-8000-00000000ac00', name: 'Acme', role: 'admin' as const };
const BETA = { id: '0193a6a4-0000-7000-8000-00000000be00', name: 'Beta', role: 'agent' as const };

const server = setupServer(getGetMeMockHandler(ME));
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

/** GET /me/tenants as a small backend: the active company follows POST /me/active-tenant. */
interface Company {
  id: string;
  name: string;
  role: 'admin' | 'supervisor' | 'agent';
  last_used_at: string | null;
}

function companiesBackend(items: Company[], active: string | null) {
  const state = { active, calls: [] as string[] };
  server.use(
    http.get('*/api/v1/me/tenants', () => HttpResponse.json({ items, active_tenant_id: state.active })),
    getSetActiveTenantMockHandler(async ({ request }) => {
      const { tenant_id } = (await request.json()) as { tenant_id: string };
      state.active = tenant_id;
      state.calls.push(tenant_id);
      const t = items.find((i) => i.id === tenant_id) ?? ACME;
      return { id: t.id, name: t.name, role: t.role };
    }),
  );
  return state;
}

describe('company guard (spec 0004 §9)', () => {
  it('without companies goes to /welcome, and creating one enters it', async () => {
    let created = false;
    server.use(
      http.get('*/api/v1/me/tenants', () =>
        HttpResponse.json(
          created
            ? { items: [{ ...ACME, last_used_at: null }], active_tenant_id: ACME.id }
            : { items: [], active_tenant_id: null },
        ),
      ),
      getCreateTenantMockHandler(async ({ request }) => {
        expect(await request.json()).toMatchObject({ name: 'Acme' });
        created = true;
        return ACME;
      }),
    );
    const { router } = renderApp('/');
    expect(await screen.findByRole('heading', { name: 'Bienvenido/a' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/welcome');

    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Nombre de la empresa'), '  Acme ');
    await user.click(screen.getByRole('button', { name: 'Crear empresa' }));
    expect(await screen.findByRole('heading', { name: 'Bandeja' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/');
  });

  it('with creation disabled keeps only the invitation text', async () => {
    server.use(
      http.get('*/api/v1/me/tenants', () => HttpResponse.json({ items: [], active_tenant_id: null })),
      http.post('*/api/v1/tenants', () => problem(403, 'tenant_creation_disabled')),
    );
    renderApp('/welcome');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Nombre de la empresa'), 'Acme');
    await user.click(screen.getByRole('button', { name: 'Crear empresa' }));
    expect(await screen.findByText(/no se pueden crear empresas/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Crear empresa' })).not.toBeInTheDocument();
  });

  it('chooses the most recently used company when the session has none', async () => {
    const state = companiesBackend(
      [
        { ...ACME, last_used_at: '2026-12-01T10:00:00Z' },
        { ...BETA, last_used_at: '2026-12-06T10:00:00Z' },
      ],
      null,
    );
    renderApp('/');
    expect(await screen.findByRole('heading', { name: 'Bandeja' })).toBeInTheDocument();
    expect(state.calls).toEqual([BETA.id]);
  });

  it('choosing the company already active changes nothing', async () => {
    const state = companiesBackend(
      [
        { ...ACME, last_used_at: '2026-12-06T10:00:00Z' },
        { ...BETA, last_used_at: null },
      ],
      ACME.id,
    );
    server.use(http.get('*/api/v1/me/sessions', () => HttpResponse.json({ items: [] })));
    const { router } = renderApp('/settings/profile');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Nombre'), ' sin guardar');
    await user.click(await screen.findByRole('button', { name: /Acme/ }));
    await user.click(screen.getByRole('menuitemradio', { name: /Acme/ }));
    await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    expect(state.calls).toEqual([]);
    expect(router.state.location.pathname).toBe('/settings/profile');
    expect(screen.getByLabelText('Nombre')).toHaveValue('Dev sin guardar');
  });

  it('switches company from the menu and forgets the cache', async () => {
    const state = companiesBackend(
      [
        { ...ACME, last_used_at: '2026-12-06T10:00:00Z' },
        { ...BETA, last_used_at: null },
      ],
      ACME.id,
    );
    const { queryClient } = renderApp('/');
    const user = userEvent.setup();
    const switcher = await screen.findByRole('button', { name: /Acme/ });
    // Kept without observers (the tests otherwise drop it at once, and the check would be empty).
    queryClient.setQueryDefaults(['tenancy', 'members'], { gcTime: Infinity });
    queryClient.setQueryData(['tenancy', 'members'], ['of Acme']);

    await user.click(switcher);
    await user.click(screen.getByRole('menuitemradio', { name: 'Beta · Agente' }));
    await waitFor(() => expect(state.calls).toEqual([BETA.id]));
    expect(await screen.findByRole('button', { name: /Beta/ })).toBeInTheDocument();
    expect(screen.queryByText('Acme')).not.toBeInTheDocument();
    expect(queryClient.getQueryData(['tenancy', 'members'])).toBeUndefined();
  });
});

it('a 403 no_active_tenant in the middle of use asks to choose again', async () => {
  const onNoActiveTenant = vi.fn();
  const client = createQueryClient({ onNoActiveTenant });
  await client
    .fetchQuery({ queryKey: ['x'], queryFn: () => Promise.reject(new NoActiveTenantError()) })
    .catch(() => {});
  expect(onNoActiveTenant).toHaveBeenCalledOnce();
});
