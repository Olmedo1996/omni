import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0034 in the panel: an admin creates a policy in minutes and hours, and the reports show
// the SLA tab with the hit rate of the finished SLAs and the latest misses.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const POLICY = {
  id: '0193a6a4-0000-7000-8000-0000000051a1',
  name: 'Soporte',
  description: '',
  first_response_seconds: 900,
  next_response_seconds: null,
  resolution_seconds: 28800,
  business_hours: true,
  version: 1,
  archived: false,
  updated_at: new Date().toISOString(),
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
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('SLA settings (spec 0034 §9)', () => {
  it('lists the policies and creates one with its targets in minutes and hours', async () => {
    const created: unknown[] = [];
    let policies = [POLICY];
    server.use(
      ...base(),
      http.get('*/api/v1/sla-policies', () => HttpResponse.json({ items: policies })),
      http.post('*/api/v1/sla-policies', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        created.push(body);
        const p = { ...POLICY, ...body, id: '0193a6a4-0000-7000-8000-0000000051a2' };
        policies = [...policies, p];
        return HttpResponse.json(p, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/sla');
    const row = (await screen.findByText('Soporte')).closest('tr') as HTMLElement;
    expect(within(row).getByText('1.ª resp. 15 min · Resol. 8 h')).toBeInTheDocument();
    expect(within(row).getByText('Horario laboral')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Nueva política' }));
    const dialog = await screen.findByRole('dialog', { name: 'Nueva política' });
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    expect(await within(dialog).findByText('Completa al menos un objetivo.')).toBeInTheDocument();
    expect(created).toHaveLength(0);

    await user.type(within(dialog).getByLabelText('Nombre'), 'VIP');
    await user.type(within(dialog).getByLabelText('Primera respuesta'), '5');
    await user.type(within(dialog).getByLabelText('Resolución'), '2');
    await user.selectOptions(within(dialog).getByLabelText('Unidad de Resolución'), 'hours');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(created).toHaveLength(1));
    expect(created[0]).toMatchObject({
      name: 'VIP',
      first_response_seconds: 300,
      next_response_seconds: null,
      resolution_seconds: 7200,
      business_hours: false,
    });
    expect(await screen.findByText('Política creada.')).toBeInTheDocument();
  });

  it('marks an archived policy when the archived ones are shown', async () => {
    const asked: string[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/sla-policies', ({ request }) => {
        const all = new URL(request.url).searchParams.get('archived') === 'true';
        asked.push(all ? 'all' : 'active');
        return HttpResponse.json({ items: all ? [{ ...POLICY, archived: true }] : [] });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/sla');
    expect(await screen.findByText('Aún no hay políticas')).toBeInTheDocument();
    await user.click(screen.getByLabelText('Mostrar archivadas'));
    const row = (await screen.findByText('Soporte')).closest('tr') as HTMLElement;
    expect(within(row).getByText('Archivada')).toBeInTheDocument();
    expect(asked).toEqual(['active', 'all']);
  });
});

describe('SLA report (spec 0034 §9)', () => {
  it('shows the hit rate of the finished SLAs and the latest misses', async () => {
    server.use(
      ...base(),
      http.get('*/api/v1/sla-policies', () => HttpResponse.json({ items: [POLICY] })),
      http.get('*/api/v1/reports/sla', () =>
        HttpResponse.json({
          range: { from: '2026-11-21', to: '2026-12-20' },
          time_zone: 'UTC',
          cycles: 4,
          conversations: 5,
          hit: 3,
          missed: 1,
          misses: 1,
          items: [
            {
              kind: 'first_response',
              missed_at: '2026-12-19T10:00:00Z',
              due_at: '2026-12-19T10:00:00Z',
              conversation_id: '0193a6a4-0000-7000-8000-00000000c001',
              conversation_number: 42,
              policy_id: POLICY.id,
              policy_name: 'Soporte',
              inbox_id: '0193a6a4-0000-7000-8000-00000000b001',
              team_id: null,
              assignee_id: null,
              contact_name: 'Ana López',
            },
          ],
        }),
      ),
    );
    renderApp('/reports?tab=sla');
    const section = await screen.findByRole('region', { name: 'SLA' });
    expect(await within(section).findByText('75 %')).toBeInTheDocument();
    expect(within(section).getByRole('link', { name: '#42' })).toBeInTheDocument();
    expect(within(section).getByText('Ana López')).toBeInTheDocument();
  });
});
