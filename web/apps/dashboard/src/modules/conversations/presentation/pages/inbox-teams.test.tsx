import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0019 in the inbox: the team views, the team of each row and handing a conversation over.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const BILLING = '0193a6a4-0000-7000-8000-0000000000b1';
const SUPPORT = '0193a6a4-0000-7000-8000-0000000000b2';
const EVA = '0193a6a4-0000-7000-8000-0000000000e1';

const team = (id: string, name: string, isMember: boolean) => ({
  id,
  name,
  description: '',
  member_count: 1,
  is_member: isMember,
  created_at: '2026-12-01T10:00:00Z',
});
const member = (id: string, name: string) => ({
  user_id: id,
  display_name: name,
  email: `${name.toLowerCase()}@example.com`,
  role: 'agent',
  joined_at: '2026-12-01T10:00:00Z',
});

const conv = (over: Record<string, unknown> = {}) => ({
  id: 'k1',
  number: 7,
  inbox_id: 'i1',
  contact_id: 'p1',
  status: 'open',
  assignee_id: null,
  team_id: null,
  last_seq: 1,
  unread: false,
  version: 3,
  last_activity_at: '2026-12-10T10:00:00Z',
  created_at: '2026-12-10T09:00:00Z',
  ...over,
});
const contact = {
  id: 'p1',
  name: 'Beto Ruiz',
  email: null,
  phone: null,
  blocked: false,
  deleted: false,
  erased: false,
  version: 1,
  identities: [],
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
};

function base() {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/contacts/p1', () => HttpResponse.json(contact)),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 2, unassigned: 5, open: 9, resolved: 40 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () =>
      HttpResponse.json({
        items: [
          { ...member(ME.id, 'Ana'), role: 'agent' },
          { ...member(EVA, 'Eva'), role: 'agent' },
        ],
      }),
    ),
    http.get('*/api/v1/teams', () =>
      HttpResponse.json({ items: [team(SUPPORT, 'Soporte', false), team(BILLING, 'Facturación', true)] }),
    ),
    http.get(`*/api/v1/teams/${BILLING}/members`, () => HttpResponse.json({ items: [member(ME.id, 'Ana')] })),
    http.get(`*/api/v1/teams/${SUPPORT}/members`, () => HttpResponse.json({ items: [member(EVA, 'Eva')] })),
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

describe('inbox teams (spec 0019)', () => {
  it('lists my teams in the menu and opens a team view that asks for its conversations', async () => {
    const urls: URL[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({ items: [conv({ team_id: BILLING })] });
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    const row = await screen.findByRole('link', { name: /^Conversación n\.º 7\b/ });
    expect(await within(row).findByText('Facturación')).toBeInTheDocument();

    const nav = screen.getByRole('navigation', { name: 'Principal' });
    // Only the teams of the person: Soporte is not one of them.
    expect(within(nav).queryByRole('link', { name: 'Soporte' })).not.toBeInTheDocument();
    await user.click(within(nav).getByRole('link', { name: 'Facturación' }));
    await waitFor(() => expect(urls.at(-1)?.searchParams.get('team_id')).toBe(BILLING));
    expect(screen.getByRole('heading', { level: 1, name: 'Facturación' })).toBeInTheDocument();

    await user.click(within(nav).getByRole('link', { name: 'Mis equipos' }));
    await waitFor(() => expect(urls.at(-1)?.searchParams.get('team')).toBe('mine'));
    expect(urls.at(-1)?.searchParams.get('team_id')).toBeNull();
  });

  it('ignores a team in the address that is not a team view', async () => {
    const urls: URL[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({ items: [] });
      }),
    );
    renderApp('/?team=../../x');
    await waitFor(() => expect(urls[0]).toBeDefined());
    expect(urls[0]?.searchParams.get('team')).toBeNull();
    expect(urls[0]?.searchParams.get('team_id')).toBeNull();
  });

  it('hands an unowned conversation to a team with the version it read', async () => {
    const calls: { ifMatch: string | null; body: unknown }[] = [];
    let current = conv();
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [current] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(current)),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
      http.put('*/api/v1/conversations/k1/team', async ({ request }) => {
        const body = (await request.json()) as { team_id: string | null };
        calls.push({ ifMatch: request.headers.get('If-Match'), body });
        current = conv({ team_id: body.team_id, version: 4 });
        return HttpResponse.json(current);
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('combobox', { name: 'Equipo' }));
    await user.click(await screen.findByRole('option', { name: 'Soporte' }));
    await waitFor(() => expect(calls[0]).toBeDefined());
    expect(calls[0]).toEqual({ ifMatch: '"3"', body: { team_id: SUPPORT } });
  });

  it('warns before handing over when the owner is not in the new team', async () => {
    const calls: unknown[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv({ assignee_id: ME.id, team_id: BILLING }))),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
      http.put('*/api/v1/conversations/k1/team', async ({ request }) => {
        calls.push(await request.json());
        return HttpResponse.json(conv({ team_id: SUPPORT, version: 4 }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('combobox', { name: 'Equipo' }));
    await user.click(await screen.findByRole('option', { name: 'Soporte' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveTextContent('Ana no está en Soporte');
    await user.click(within(dialog).getByRole('button', { name: 'Cancelar' }));
    expect(calls).toEqual([]);

    await user.click(screen.getByRole('combobox', { name: 'Equipo' }));
    await user.click(await screen.findByRole('option', { name: 'Soporte' }));
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Sí, derivar' }));
    await waitFor(() => expect(calls).toEqual([{ team_id: SUPPORT }]));
  });

  it('puts the members of the team first when choosing who takes it', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv({ team_id: SUPPORT }))),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('button', { name: 'Asignar' }));
    const menu = await screen.findByRole('menu');
    const group = await within(menu).findByRole('group', { name: 'Soporte' });
    expect(within(group).getByRole('menuitem', { name: 'Eva' })).toBeInTheDocument();
  });

  it('shows the message when the team was deleted meanwhile', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv())),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
      http.put('*/api/v1/conversations/k1/team', () => problem(422, 'unknown_team')),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('combobox', { name: 'Equipo' }));
    await user.click(await screen.findByRole('option', { name: 'Soporte' }));
    expect(await screen.findByText('Ese equipo ya no existe. Elige otro.')).toBeInTheDocument();
  });
});
