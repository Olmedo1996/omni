import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';

import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0050 §9 in the panel: an admin reads who changed what, opens the detail, filters and
// pages through the log.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ANA = '0193a6a4-0000-7000-8000-000000000003';
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';

const ROLE = {
  id: '0193a6a4-0000-7000-8000-0000000e0001',
  at: '2027-01-15T10:00:00Z',
  actor_type: 'user',
  actor_id: ME.id,
  actor_label: 'Bruno Díaz',
  action: 'member.role_changed',
  target_type: 'member',
  target_id: ANA,
  target_label: 'Ana Pérez',
  changes: { role: { old: 'agent', new: 'supervisor' } },
  ip: '203.0.113.0',
  user_agent: 'Mozilla/5.0',
  request_id: 'req-1',
};
const PROVIDER = {
  ...ROLE,
  id: '0193a6a4-0000-7000-8000-0000000e0002',
  at: '2027-01-14T09:00:00Z',
  action: 'ai.provider_updated',
  target_type: 'ai_provider',
  target_label: 'OpenAI',
  changes: { api_key: { changed: true }, name: { old: 'OpenAI viejo', new: 'OpenAI' } },
};
const SYSTEM = {
  ...ROLE,
  id: '0193a6a4-0000-7000-8000-0000000e0003',
  at: '2027-01-13T08:00:00Z',
  actor_type: 'system',
  actor_id: null,
  actor_label: 'Omni',
  action: 'inbox.credentials_changed',
  target_type: 'inbox',
  target_label: 'Ventas',
  changes: {},
  ip: null,
};

function base() {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/tenant', () =>
      HttpResponse.json({
        id: ACME,
        name: 'Acme',
        default_locale: 'es',
        time_zone: 'UTC',
        version: 1,
        my_role: 'admin',
      }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
    http.get('*/api/v1/audit-log/actions', () =>
      HttpResponse.json({
        items: [
          { action: 'ai.provider_updated', target_type: 'ai_provider' },
          { action: 'member.role_changed', target_type: 'member' },
        ],
      }),
    ),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('Audit log (spec 0050 §9)', () => {
  it('lists who changed what, shows the detail with secrets as changed, and pages', async () => {
    const asked: URLSearchParams[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/audit-log', ({ request }) => {
        const q = new URL(request.url).searchParams;
        asked.push(q);
        if (q.get('cursor') === 'next') return HttpResponse.json({ items: [SYSTEM] });
        return HttpResponse.json({ items: [ROLE, PROVIDER], next_cursor: 'next' });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/audit');

    const table = await screen.findByRole('table', { name: 'Registro de auditoría' });
    expect(within(table).getAllByText('Bruno Díaz')).toHaveLength(2);
    expect(within(table).getByText('Ana Pérez')).toBeInTheDocument();
    expect(within(table).getAllByText('203.0.113.0')).toHaveLength(2);

    await user.click(screen.getByRole('button', { name: 'Ver el detalle de Editó un proveedor de IA' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Cambió (el valor no se guarda)')).toBeInTheDocument();
    expect(within(dialog).getByText('OpenAI viejo')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Cerrar' }));

    await user.click(screen.getByRole('button', { name: 'Cargar más' }));
    expect(await screen.findByText('Cambió las credenciales de una bandeja')).toBeInTheDocument();
    expect(screen.getAllByText('Omni').length).toBeGreaterThan(0);
    expect(screen.queryByRole('button', { name: 'Cargar más' })).not.toBeInTheDocument();
    expect(asked.at(-1)?.get('cursor')).toBe('next');
  });

  it('filters by the address: event and days', async () => {
    let last: URLSearchParams | undefined;
    server.use(
      ...base(),
      http.get('*/api/v1/audit-log', ({ request }) => {
        last = new URL(request.url).searchParams;
        return HttpResponse.json({ items: [] });
      }),
    );
    renderApp('/settings/audit?action=member.role_changed&from=2027-01-01&to=2027-01-31');
    expect(await screen.findByText('Ningún evento coincide con los filtros.')).toBeInTheDocument();
    expect(last?.get('action')).toBe('member.role_changed');
    expect(last?.get('from')).toBeTruthy();
    expect(last?.get('to')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Quitar filtros' })).toBeInTheDocument();
  });

  it('says so when the log is empty', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/audit-log', () => HttpResponse.json({ items: [] })),
    );
    renderApp('/settings/audit');
    expect(await screen.findByText('Aún no hay eventos')).toBeInTheDocument();
  });
});
