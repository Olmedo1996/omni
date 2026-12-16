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
const EVA = {
  user_id: '0193a6a4-0000-7000-8000-0000000000e1',
  display_name: 'Eva',
  email: 'eva@example.com',
  role: 'agent' as const,
  joined_at: '2026-12-02T10:00:00Z',
  auto_assign: true,
};
const ANA = { ...EVA, user_id: ME.id, display_name: 'Ana', email: 'ana@example.com', role: 'admin' as const };
const CONTACT = '0193a6a4-0000-7000-8000-0000000000c1';

const inbox = (over: Record<string, unknown> = {}) => ({
  id: 'i1',
  name: 'Ventas',
  reply_policy: 'open',
  reopen_window_days: 7,
  sender_name_style: 'friendly',
  business_name: null,
  version: 1,
  archived: false,
  member_count: 2,
  my_access: 'admin',
  created_at: '2026-12-01T10:00:00Z',
  connection: { provider: 'dev_fake', status: 'active' },
  auto_assign: false,
  ...over,
});

const QUEUE = {
  auto_assign: true,
  max_per_agent: 2,
  waiting: 1,
  items: [
    {
      id: 'c1',
      number: 7,
      contact_id: CONTACT,
      team_id: null,
      priority: 'none',
      waiting_since: '2026-12-15T10:00:00Z',
      waiting_reason: 'all_at_limit',
    },
  ],
  members: [
    { user_id: EVA.user_id, auto_assign: true, status: 'online', connected: true, active: 3, active_in_inbox: 2 },
    { user_id: ME.id, auto_assign: false, status: 'busy', connected: false, active: 0, active_in_inbox: 0 },
  ],
};

function as(role: 'admin' | 'supervisor' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [ANA, EVA] })),
    http.get('*/api/v1/me/availability', () => HttpResponse.json({ status: 'online' })),
    http.get(`*/api/v1/contacts/${CONTACT}`, () =>
      HttpResponse.json({
        id: CONTACT,
        name: 'Rosa',
        email: null,
        phone: null,
        blocked: false,
        deleted: false,
        erased: false,
        version: 1,
        identities: [],
        created_at: '2026-12-01T10:00:00Z',
        updated_at: '2026-12-01T10:00:00Z',
      }),
    ),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('the Asignación tab of an inbox (spec 0027)', () => {
  it('an admin turns it on with a limit, excludes a member and sees the queue', async () => {
    const patches: unknown[] = [];
    const memberPatches: unknown[] = [];
    let current = inbox();
    let members = [ANA, EVA];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(current)),
      http.patch('*/api/v1/inboxes/i1', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        patches.push(body);
        current = inbox({ version: 2, auto_assign: body.auto_assign, auto_assign_max_per_agent: 2 });
        return HttpResponse.json(current);
      }),
      http.get('*/api/v1/inboxes/i1/members', () => HttpResponse.json({ items: members })),
      http.patch(`*/api/v1/inboxes/i1/members/${ME.id}`, async ({ request }) => {
        const body = (await request.json()) as { auto_assign: boolean };
        memberPatches.push(body);
        members = [{ ...ANA, auto_assign: body.auto_assign }, EVA];
        return HttpResponse.json({ items: members });
      }),
      http.get('*/api/v1/inboxes/i1/assignment-queue', () => HttpResponse.json(QUEUE)),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Asignación' }));

    const toggle = await screen.findByRole('checkbox', { name: 'Asignar conversaciones automáticamente' });
    expect(toggle).not.toBeChecked();
    await user.click(toggle);
    await user.type(screen.getByLabelText('Máximo por agente'), '2');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(patches).toEqual([{ version: 1, auto_assign: true, auto_assign_max_per_agent: 2 }]));
    expect(await screen.findByText('Cambios guardados.')).toBeInTheDocument();

    const mine = screen.getByRole('checkbox', { name: 'Ana recibe automáticamente' });
    expect(mine).toBeChecked();
    await user.click(mine);
    await waitFor(() => expect(memberPatches).toEqual([{ auto_assign: false }]));
    await waitFor(() => expect(screen.getByRole('checkbox', { name: 'Ana recibe automáticamente' })).not.toBeChecked());

    const queue = await screen.findByRole('region', { name: 'Cola de asignación' });
    expect(within(queue).getByText('1 conversación en espera')).toBeInTheDocument();
    expect(within(queue).getByText('Máximo 2 por persona')).toBeInTheDocument();
    expect(within(queue).getByText('2 aquí · 3 en total')).toBeInTheDocument();
    expect(within(queue).getByText('todos en su límite')).toBeInTheDocument();
    expect(await within(queue).findByRole('link', { name: '#7 Rosa' })).toBeInTheDocument();
  });

  it('an agent sees the settings read-only and no queue', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/inboxes/i1', () =>
        HttpResponse.json(inbox({ my_access: 'member', auto_assign: true, auto_assign_max_per_agent: 3 })),
      ),
      http.get('*/api/v1/inboxes/i1/members', () => HttpResponse.json({ items: [ANA, EVA] })),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Asignación' }));
    expect(await screen.findByRole('checkbox', { name: 'Asignar conversaciones automáticamente' })).toBeDisabled();
    expect(screen.getByLabelText('Máximo por agente')).toHaveValue(3);
    expect(screen.getByRole('checkbox', { name: 'Eva recibe automáticamente' })).toBeDisabled();
    expect(screen.getByText('Solo un administrador de la bandeja cambia estos ajustes.')).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Cola de asignación' })).not.toBeInTheDocument();
  });

  it('a supervisor sees the queue, and its empty state', async () => {
    server.use(
      ...as('supervisor'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox({ my_access: 'member', auto_assign: true }))),
      http.get('*/api/v1/inboxes/i1/members', () => HttpResponse.json({ items: [ANA, EVA] })),
      http.get('*/api/v1/inboxes/i1/assignment-queue', () =>
        HttpResponse.json({ ...QUEUE, max_per_agent: undefined, waiting: 0, items: [] }),
      ),
    );
    renderApp('/settings/inboxes/i1');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('tab', { name: 'Asignación' }));
    const queue = await screen.findByRole('region', { name: 'Cola de asignación' });
    expect(await within(queue).findByText('Nadie en espera.')).toBeInTheDocument();
    expect(within(queue).getByText('Sin límite por persona')).toBeInTheDocument();
  });
});
