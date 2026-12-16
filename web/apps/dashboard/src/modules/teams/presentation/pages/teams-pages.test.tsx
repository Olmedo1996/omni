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
const T1 = '0193a6a4-0000-7000-8000-0000000000b1';
const EVA = {
  user_id: '0193a6a4-0000-7000-8000-0000000000e1',
  display_name: 'Eva',
  email: 'eva@example.com',
  role: 'agent' as const,
  joined_at: '2026-12-02T10:00:00Z',
};
const ANA = { ...EVA, user_id: ME.id, display_name: 'Ana', email: 'ana@example.com', role: 'admin' as const };

const team = (over: Record<string, unknown> = {}) => ({
  id: T1,
  name: 'Facturación',
  description: 'Cobros y facturas',
  member_count: 1,
  is_member: true,
  created_at: '2026-12-01T10:00:00Z',
  ...over,
});

function as(role: 'admin' | 'supervisor' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [ANA, EVA] })),
  ];
}

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('/settings/teams', () => {
  it('admins see the teams and create one, which then opens', async () => {
    const created: unknown[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [team()] })),
      http.post('*/api/v1/teams', async ({ request }) => {
        created.push(await request.json());
        return HttpResponse.json(team({ id: 'new', name: 'Soporte', description: '', member_count: 0 }), {
          status: 201,
        });
      }),
      http.get('*/api/v1/teams/new', () => HttpResponse.json(team({ id: 'new', name: 'Soporte', description: '' }))),
      http.get('*/api/v1/teams/new/members', () => HttpResponse.json({ items: [] })),
    );
    const user = userEvent.setup();
    renderApp('/settings/teams');
    const table = await screen.findByRole('table', { name: 'Equipos' });
    expect(within(table).getByRole('link', { name: 'Abrir Facturación' })).toBeInTheDocument();
    expect(within(table).getByText('Cobros y facturas')).toBeInTheDocument();
    // The settings entry exists for admins.
    expect(screen.getByRole('link', { name: 'Equipos' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Nuevo equipo' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('textbox', { name: 'Nombre' }), '  Soporte ');
    await user.click(within(dialog).getByRole('button', { name: 'Crear equipo' }));
    await waitFor(() => expect(created).toEqual([{ name: 'Soporte', description: '' }]));
    expect(await screen.findByRole('heading', { level: 1, name: 'Soporte' })).toBeInTheDocument();
  });

  it('says when the name is taken, without closing the dialog', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
      http.post('*/api/v1/teams', () => problem(409, 'team_name_taken')),
    );
    const user = userEvent.setup();
    renderApp('/settings/teams');
    expect(await screen.findByText('Aún no hay equipos')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Nuevo equipo' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('textbox', { name: 'Nombre' }), 'Facturación');
    await user.click(within(dialog).getByRole('button', { name: 'Crear equipo' }));
    expect(await within(dialog).findByText('Ya hay un equipo con ese nombre.')).toBeInTheDocument();
  });

  it('agents see the teams but cannot create, and have no settings entry', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [team()] })),
    );
    renderApp('/settings/teams');
    expect(await screen.findByRole('table', { name: 'Equipos' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Nuevo equipo' })).not.toBeInTheDocument();
    const nav = screen.getByRole('navigation', { name: 'Principal' });
    expect(within(nav).queryByRole('link', { name: 'Equipos' })).not.toBeInTheDocument();
  });
});

describe('/settings/teams/$teamId', () => {
  it('turns off handing out its conversations automatically (spec 0027)', async () => {
    const bodies: unknown[] = [];
    let current = team({ auto_assign: true });
    server.use(
      ...as('admin'),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [current] })),
      http.get(`*/api/v1/teams/${T1}`, () => HttpResponse.json(current)),
      http.patch(`*/api/v1/teams/${T1}`, async ({ request }) => {
        bodies.push(await request.json());
        current = team({ auto_assign: false });
        return HttpResponse.json(current);
      }),
      http.get(`*/api/v1/teams/${T1}/members`, () => HttpResponse.json({ items: [ANA] })),
    );
    const user = userEvent.setup();
    renderApp(`/settings/teams/${T1}`);
    const box = await screen.findByRole('checkbox', { name: 'Repartir automáticamente entre los miembros' });
    expect(box).toBeChecked();
    await user.click(box);
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(bodies).toEqual([{ auto_assign: false }]));
    await waitFor(() =>
      expect(screen.getByRole('checkbox', { name: 'Repartir automáticamente entre los miembros' })).not.toBeChecked(),
    );
  });

  it('renames only what changed, adds and removes members and deletes the team', async () => {
    const calls: { method: string; url: string; body?: unknown }[] = [];
    let members: (typeof ANA | typeof EVA)[] = [ANA];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [team()] })),
      http.get(`*/api/v1/teams/${T1}`, () => HttpResponse.json(team())),
      http.patch(`*/api/v1/teams/${T1}`, async ({ request }) => {
        const body = await request.json();
        calls.push({ method: 'PATCH', url: 'team', body });
        return HttpResponse.json(team({ name: 'Cobros' }));
      }),
      http.get(`*/api/v1/teams/${T1}/members`, () => HttpResponse.json({ items: members })),
      http.post(`*/api/v1/teams/${T1}/members`, async ({ request }) => {
        const body = await request.json();
        calls.push({ method: 'POST', url: 'members', body });
        members = [ANA, EVA];
        return HttpResponse.json({ items: members });
      }),
      http.delete(`*/api/v1/teams/${T1}/members/${EVA.user_id}`, () => {
        calls.push({ method: 'DELETE', url: 'member' });
        members = [ANA];
        return new HttpResponse(null, { status: 204 });
      }),
      http.delete(`*/api/v1/teams/${T1}`, () => {
        calls.push({ method: 'DELETE', url: 'team' });
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderApp(`/settings/teams/${T1}`);
    const name = await screen.findByRole('textbox', { name: 'Nombre' });
    await user.clear(name);
    await user.type(name, 'Cobros');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(calls[0]).toEqual({ method: 'PATCH', url: 'team', body: { name: 'Cobros' } }));
    expect(await screen.findByText('Guardado.')).toBeInTheDocument();

    await user.click(screen.getByRole('combobox', { name: 'Añadir a una persona' }));
    await user.click(await screen.findByRole('option', { name: 'Eva' }));
    await user.click(screen.getByRole('button', { name: 'Añadir' }));
    await waitFor(() =>
      expect(calls[1]).toEqual({ method: 'POST', url: 'members', body: { user_ids: [EVA.user_id] } }),
    );

    await user.click(await screen.findByRole('button', { name: 'Quitar a Eva' }));
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Sí, quitar' }));
    await waitFor(() => expect(calls[2]).toEqual({ method: 'DELETE', url: 'member' }));

    await user.click(screen.getByRole('button', { name: 'Borrar equipo' }));
    const confirm = await screen.findByRole('alertdialog');
    expect(confirm).toHaveTextContent('Sus conversaciones quedarán sin equipo');
    await user.click(within(confirm).getByRole('button', { name: 'Sí, borrar' }));
    await waitFor(() => expect(calls[3]).toEqual({ method: 'DELETE', url: 'team' }));
    expect(await screen.findByRole('heading', { level: 1, name: 'Equipos' })).toBeInTheDocument();
  });
});
