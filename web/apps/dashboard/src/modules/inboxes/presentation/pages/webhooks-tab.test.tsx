import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, within } from '@testing-library/react';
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

const inbox = (access: 'admin' | 'member') => ({
  id: 'i1',
  name: 'Ventas',
  reply_policy: 'open',
  reopen_window_days: 7,
  sender_name_style: 'friendly',
  business_name: null,
  version: 1,
  archived: false,
  member_count: 1,
  my_access: access,
  created_at: '2026-12-01T10:00:00Z',
  connection: { provider: 'simulator', status: 'active', external_id: 'a', webhook_url: null },
});

const receipt = (id: string, status: string, over: Record<string, unknown> = {}) => ({
  id,
  kind: 'message',
  status,
  provider_event_id: `ev-${id}`,
  received_at: '2026-12-13T10:00:00Z',
  replay_count: 0,
  ...over,
});

function as(role: 'admin' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/providers', () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('webhook diagnostics tab', () => {
  it('is only offered to administrators', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox('member'))),
    );
    renderApp('/settings/inboxes/i1');
    expect(await screen.findByRole('tab', { name: 'Conexión' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Webhooks' })).not.toBeInTheDocument();
  });

  it('shows the health and the counters, and replays a failed receipt after confirming', async () => {
    const replayed: string[] = [];
    let failed = true;
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox('admin'))),
      http.get('*/api/v1/inboxes/i1/webhooks', () =>
        HttpResponse.json({
          health: failed ? 'failing' : 'healthy',
          summary: {
            pending: 0,
            processed: 4,
            discarded: 0,
            failed: failed ? 1 : 0,
            last_received_at: '2026-12-13T10:00:00Z',
          },
          items: [
            receipt('r1', failed ? 'failed' : 'pending', { outcome: 'retries_exhausted' }),
            receipt('r2', 'processed'),
          ],
        }),
      ),
      http.post('*/api/v1/inboxes/i1/webhooks/r1/replay', ({ params }) => {
        replayed.push(String(params.receipt_id ?? 'r1'));
        failed = false;
        return new HttpResponse(null, { status: 202 });
      }),
    );
    renderApp('/settings/inboxes/i1');
    await userEvent.click(await screen.findByRole('tab', { name: 'Webhooks' }));

    expect(await screen.findByText('Con fallos')).toBeInTheDocument();
    const counters = screen.getByLabelText('Últimas 24 horas');
    expect(within(counters).getByText('Procesados').nextSibling).toHaveTextContent('4');
    expect(within(counters).getByText('Fallidos').nextSibling).toHaveTextContent('1');
    // The event content is never part of the screen.
    expect(screen.queryByText(/hola/i)).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
    expect(await screen.findByText('¿Reintentar este recibo?')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Sí, reintentar' }));

    expect(await screen.findByText('Funciona')).toBeInTheDocument();
    expect(replayed).toEqual(['r1']);
    expect(screen.queryByRole('button', { name: 'Reintentar' })).not.toBeInTheDocument();
  });

  it('explains a receipt that cannot be replayed and offers to load more', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json(inbox('admin'))),
      http.get('*/api/v1/inboxes/i1/webhooks', ({ request }) => {
        const cursor = new URL(request.url).searchParams.get('cursor');
        return HttpResponse.json({
          health: 'healthy',
          summary: { pending: 0, processed: 2, discarded: 0, failed: 0 },
          items: [cursor ? receipt('r3', 'processed') : receipt('r1', 'failed', { outcome: 'retries_exhausted' })],
          ...(cursor ? {} : { next_cursor: 'abc' }),
        });
      }),
      http.post('*/api/v1/inboxes/i1/webhooks/r1/replay', () =>
        HttpResponse.json(
          {
            type: 'about:blank',
            title: 'x',
            status: 409,
            code: 'receipt_not_replayable',
            instance: '/x',
            request_id: 'r',
          },
          { status: 409, headers: { 'Content-Type': 'application/problem+json' } },
        ),
      ),
    );
    renderApp('/settings/inboxes/i1');
    await userEvent.click(await screen.findByRole('tab', { name: 'Webhooks' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Cargar más' }));
    expect(await screen.findAllByRole('row')).toHaveLength(3); // header + two receipts
    expect(screen.queryByRole('button', { name: 'Cargar más' })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Reintentar' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Sí, reintentar' }));
    expect(
      await screen.findByText('Solo se puede reintentar un recibo fallido. Recarga la lista.'),
    ).toBeInTheDocument();
  });
});
