import {
  getGetMeMockHandler,
  getGetTenantMockHandler,
  getListInvitationsMockHandler,
  getListMembersMockHandler,
  getRemoveMemberMockHandler,
} from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { setLocale } from '@/shared/i18n';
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
const ANA = {
  user_id: ME.id,
  display_name: 'Ana',
  email: 'ana@example.com',
  role: 'admin' as const,
  joined_at: '2026-12-01T10:00:00Z',
};
const EVA = {
  user_id: '0193a6a4-0000-7000-8000-0000000000e1',
  display_name: 'Eva',
  email: 'eva@example.com',
  role: 'agent' as const,
  joined_at: '2026-12-02T10:00:00Z',
};
const TENANT = {
  id: ACME,
  name: 'Acme',
  default_locale: 'es' as const,
  time_zone: 'UTC',
  version: 3,
  my_role: 'admin' as const,
};

function as(role: 'admin' | 'supervisor' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

describe('/settings/general', () => {
  it('saves with the version and explains a conflict with a reload', async () => {
    let version = 3;
    const bodies: unknown[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant', () => HttpResponse.json({ ...TENANT, version })),
      http.patch('*/api/v1/tenant', async ({ request }) => {
        bodies.push(await request.json());
        if (bodies.length === 1) {
          version = 5; // someone else saved
          return problem(409, 'version_conflict');
        }
        return HttpResponse.json({ ...TENANT, name: 'Acme 2', version: 6 });
      }),
    );
    renderApp('/settings/general');
    const user = userEvent.setup();
    const name = await screen.findByLabelText('Nombre');
    await user.clear(name);
    await user.type(name, 'Acme 2');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText(/Alguien cambió esto/)).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({ name: 'Acme 2', version: 3 });

    await user.click(screen.getByRole('button', { name: 'Recargar' }));
    await waitFor(() => expect(screen.queryByText(/Alguien cambió esto/)).not.toBeInTheDocument());
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Guardado.')).toBeInTheDocument();
    expect(bodies[1]).toMatchObject({ version: 5 });
  });

  it('agents see the settings but cannot edit them', async () => {
    server.use(...as('agent'), getGetTenantMockHandler({ ...TENANT, my_role: 'agent' }));
    renderApp('/settings/general');
    expect(await screen.findByLabelText('Nombre')).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Guardar' })).not.toBeInTheDocument();
  });
});

describe('/settings/members', () => {
  it('admins change roles, see last_admin explained and remove after confirming', async () => {
    let removed = false;
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: removed ? [ANA] : [ANA, EVA] })),
      getListInvitationsMockHandler({ items: [] }),
      http.patch(`*/api/v1/tenant/members/${ANA.user_id}`, () => problem(409, 'last_admin')),
      getRemoveMemberMockHandler(() => {
        removed = true;
      }),
    );
    renderApp('/settings/members');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('combobox', { name: 'Rol de Ana' }));
    await user.click(await screen.findByRole('option', { name: 'Agente' }));
    expect(await screen.findByText(/necesita al menos un administrador/)).toBeInTheDocument();
    expect(screen.getByText('No hay invitaciones pendientes.')).toBeInTheDocument();

    // Cancelling keeps the member and returns the focus to the button.
    await user.click(screen.getByRole('button', { name: 'Quitar a Eva' }));
    expect(screen.getByRole('alertdialog', { name: '¿Quitar a Eva?' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cancelar' }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Quitar a Eva' })).toHaveFocus());
    expect(removed).toBe(false);

    await user.click(screen.getByRole('button', { name: 'Quitar a Eva' }));
    await user.click(screen.getByRole('button', { name: 'Sí, quitar' }));
    await waitFor(() => expect(screen.queryByText('eva@example.com')).not.toBeInTheDocument());
  });

  it('admins see who has two-step sign-in and reset it after confirming (spec 0036)', async () => {
    let reset = 0;
    let other = false;
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/members', () =>
        HttpResponse.json({
          items: [
            { ...ANA, mfa_enabled: false },
            { ...EVA, mfa_enabled: reset === 0 },
          ],
        }),
      ),
      getListInvitationsMockHandler({ items: [] }),
      http.post(`*/api/v1/tenant/members/${EVA.user_id}/mfa/reset`, () => {
        if (other) return problem(409, 'mfa_other_companies');
        reset++;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/members');
    const user = userEvent.setup();
    expect(await screen.findByRole('columnheader', { name: '2 pasos' })).toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: 'Restablecer 2 pasos' }));
    expect(
      screen.getByRole('alertdialog', { name: '¿Restablecer la verificación en dos pasos de Eva?' }),
    ).toBeInTheDocument();
    other = true;
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Restablecer 2 pasos' }));
    expect(await screen.findByText(/Pertenece a otras empresas/)).toBeInTheDocument();

    other = false;
    await user.click(screen.getByRole('button', { name: 'Restablecer 2 pasos' }));
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Restablecer 2 pasos' }));
    expect(await screen.findByText('Verificación en dos pasos restablecida.')).toBeInTheDocument();
    expect(reset).toBe(1);
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Restablecer 2 pasos' })).not.toBeInTheDocument());
  });

  it('agents only see the list and can leave after confirming', async () => {
    let left = false;
    server.use(
      ...as('agent'),
      getListMembersMockHandler({ items: [ANA, EVA] }),
      http.post('*/api/v1/tenant/leave', () => {
        left = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/members');
    expect(await screen.findByText('eva@example.com')).toBeInTheDocument();
    expect(screen.queryByLabelText('Rol de Eva')).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Invitaciones' })).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Salir de la empresa' }));
    await user.click(screen.getByRole('button', { name: 'Sí, salir' }));
    await waitFor(() => expect(left).toBe(true));
  });

  it('admins invite, see "enviando", resend and revoke', async () => {
    const invitations = [
      {
        id: 'i1',
        email: 'zoe@example.com',
        role: 'supervisor' as const,
        status: 'pending' as const,
        invited_by: { user_id: ANA.user_id, display_name: 'Ana' },
        expires_at: '2026-12-14T10:00:00Z',
        last_sent_at: null as string | null,
      },
    ];
    const calls: string[] = [];
    server.use(
      ...as('admin'),
      getListMembersMockHandler({ items: [ANA] }),
      http.get('*/api/v1/tenant/invitations', () => HttpResponse.json({ items: invitations })),
      http.post('*/api/v1/tenant/invitations', async ({ request }) => {
        const body = (await request.json()) as { email: string };
        if (body.email === 'zoe@example.com') return problem(409, 'invitation_pending');
        calls.push(`invite ${body.email}`);
        return HttpResponse.json({ ...invitations[0], id: 'i2', email: body.email }, { status: 201 });
      }),
      http.post('*/api/v1/tenant/invitations/i1/resend', () => {
        calls.push('resend');
        return new HttpResponse(null, { status: 202 });
      }),
      http.delete('*/api/v1/tenant/invitations/i1', () => {
        calls.push('revoke');
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp('/settings/members');
    const list = await screen.findByRole('list', { name: 'Invitaciones abiertas' });
    expect(
      within(list).getByText(/zoe@example.com · Supervisor\/a · invitado\/a por Ana · enviando/),
    ).toBeInTheDocument();

    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Email'), 'zoe@example.com');
    await user.click(screen.getByRole('button', { name: 'Invitar' }));
    expect(await screen.findByText('Ya hay una invitación pendiente para ese email.')).toBeInTheDocument();

    await user.clear(screen.getByLabelText('Email'));
    await user.type(screen.getByLabelText('Email'), 'max@example.com');
    await user.click(screen.getByRole('button', { name: 'Invitar' }));
    await waitFor(() => expect(calls).toContain('invite max@example.com'));
    await waitFor(() => expect(screen.getByLabelText('Email')).toHaveValue(''));

    await user.click(screen.getByRole('button', { name: 'Reenviar a zoe@example.com' }));
    await user.click(screen.getByRole('button', { name: 'Revocar la invitación de zoe@example.com' }));
    await waitFor(() => expect(calls).toEqual(['invite max@example.com', 'resend', 'revoke']));
  });

  it('in English shows the dates in the language and time zone of the person looking', async () => {
    server.use(
      // The first handler of a call wins: this one goes before the defaults.
      getGetMeMockHandler({ ...ME, locale: 'en', time_zone: 'Europe/Madrid' }),
      ...as('admin'),
      getListMembersMockHandler({ items: [ANA] }),
      getListInvitationsMockHandler({
        items: [
          {
            id: 'i1',
            email: 'zoe@example.com',
            role: 'agent',
            status: 'pending',
            invited_by: { user_id: ME.id, display_name: 'Ana' },
            expires_at: '2026-12-14T23:30:00Z',
            last_sent_at: '2026-12-07T10:00:00Z',
          },
        ],
      }),
    );
    await setLocale('en');
    renderApp('/settings/members');
    const list = await screen.findByRole('list', { name: 'Open invitations' });
    await waitFor(() => expect(list).toHaveTextContent('expires on Dec 15, 2026, 12:30'));
  });
});
