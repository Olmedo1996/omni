import { getGetMeMockHandler, getListInvitationsMockHandler } from '@omni/api-client/msw';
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
const ROLE = '0193a6a4-0000-7000-8000-0000000000f1';
const EVA = {
  user_id: '0193a6a4-0000-7000-8000-0000000000e1',
  display_name: 'Eva',
  email: 'eva@example.com',
  role: 'agent' as const,
  joined_at: '2026-12-02T10:00:00Z',
};
const GRANTABLE = [
  'conversations.reassign',
  'sla.apply',
  'contacts.block',
  'contacts.delete',
  'contacts.merge',
  'replies.manage',
  'reports.read',
  'knowledge.manage',
];
const LEAD = {
  id: ROLE,
  name: 'Líder de turno',
  description: 'Ve los informes',
  conversation_scope: 'all',
  permissions: ['reports.read'],
  members: 1,
  version: 2,
};

function as(role: 'admin' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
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

describe('/settings/roles (spec 0056)', () => {
  it('admins create a role, see a taken name explained, edit it and delete it moving its members', async () => {
    let items: (typeof LEAD)[] = [];
    const bodies: unknown[] = [];
    let deleted = '';
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/roles', () => HttpResponse.json({ items, grantable: GRANTABLE })),
      http.post('*/api/v1/tenant/roles', async ({ request }) => {
        const b = (await request.json()) as Record<string, unknown>;
        bodies.push(b);
        if (bodies.length === 1) return problem(422, 'role_name_taken');
        items = [{ ...LEAD, version: 1 }];
        return HttpResponse.json(items[0], { status: 201 });
      }),
      http.patch(`*/api/v1/tenant/roles/${ROLE}`, async ({ request }) => {
        bodies.push(await request.json());
        items = [{ ...LEAD, name: 'Líder', version: 2 }];
        return HttpResponse.json(items[0]);
      }),
      http.delete(`*/api/v1/tenant/roles/${ROLE}`, ({ request }) => {
        deleted = new URL(request.url).search;
        items = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/roles');
    const user = userEvent.setup();
    expect(await screen.findByText(/Aún no hay roles a medida/)).toBeInTheDocument();
    expect(screen.getByText('Supervisor/a')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Crear rol' }));
    const dialog = await screen.findByRole('dialog', { name: 'Nuevo rol' });
    await user.type(within(dialog).getByLabelText('Nombre'), 'Líder de turno');
    await user.click(within(dialog).getByLabelText('Ver los informes de toda la empresa'));
    await user.click(within(dialog).getByRole('button', { name: 'Crear rol' }));
    expect(await within(dialog).findByText('Ya hay un rol con ese nombre.')).toBeInTheDocument();
    expect(bodies[0]).toEqual({
      name: 'Líder de turno',
      description: '',
      conversation_scope: 'all',
      permissions: ['reports.read'],
    });
    await user.click(within(dialog).getByRole('button', { name: 'Crear rol' }));
    expect(await screen.findByText('Líder de turno')).toBeInTheDocument();
    expect(screen.getByText('1 miembro')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Editar el rol Líder de turno' }));
    const edit = await screen.findByRole('dialog', { name: 'Editar el rol' });
    const name = within(edit).getByLabelText('Nombre');
    await user.clear(name);
    await user.type(name, 'Líder');
    await user.click(within(edit).getByRole('combobox', { name: 'Qué conversaciones ve' }));
    await user.click(await screen.findByRole('option', { name: 'Solo aquellas en las que participa' }));
    await user.click(within(edit).getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Líder')).toBeInTheDocument();
    expect(bodies[2]).toMatchObject({
      name: 'Líder',
      version: 1,
      permissions: ['reports.read'],
      conversation_scope: 'participating',
    });

    await user.click(screen.getByRole('button', { name: 'Borrar el rol Líder' }));
    const remove = await screen.findByRole('dialog', { name: '¿Borrar el rol Líder?' });
    expect(within(remove).getByText(/1 miembro tiene este rol/)).toBeInTheDocument();
    await user.click(within(remove).getByRole('button', { name: 'Sí, borrar' }));
    await waitFor(() => expect(deleted).toBe('?version=2&move_to=agent'));
    expect(await screen.findByText(/Aún no hay roles a medida/)).toBeInTheDocument();
  });

  it('agents see the roles but cannot change them', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/tenant/roles', () => HttpResponse.json({ items: [LEAD], grantable: GRANTABLE })),
    );
    renderApp('/settings/roles');
    expect(await screen.findByText('Líder de turno')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Crear rol' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Editar el rol/ })).not.toBeInTheDocument();
  });
});

describe('/settings/members with custom roles (spec 0056)', () => {
  it('admins give a member a custom role and see its name', async () => {
    let member: Record<string, unknown> = EVA;
    const bodies: unknown[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [member] })),
      getListInvitationsMockHandler({ items: [] }),
      http.get('*/api/v1/tenant/roles', () => HttpResponse.json({ items: [LEAD], grantable: GRANTABLE })),
      http.patch(`*/api/v1/tenant/members/${EVA.user_id}`, async ({ request }) => {
        bodies.push(await request.json());
        member = { ...EVA, custom_role: { id: ROLE, name: LEAD.name, conversation_scope: 'all' } };
        return HttpResponse.json(member);
      }),
    );
    renderApp('/settings/members');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('combobox', { name: 'Rol de Eva' }));
    await user.click(await screen.findByRole('option', { name: 'Líder de turno' }));
    await waitFor(() => expect(bodies).toEqual([{ custom_role_id: ROLE }]));
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Rol de Eva' })).toHaveTextContent('Líder de turno'),
    );
  });
});
