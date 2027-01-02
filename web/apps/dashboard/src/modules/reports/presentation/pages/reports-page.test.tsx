import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0033 in the panel: the summary with its cards and chart, a table by agent, a visible
// timeout and «Mis métricas» for an agent, who sees no company reports in the menu.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const AGENT = '0193a6a4-0000-7000-8000-00000000a001';

const cards = (created: number, firstReply: number | null) => [
  { metric: 'conversations_created', counted_by: 'created', time: false, count: created, average: null, median: null },
  { metric: 'conversations_resolved', counted_by: 'resolved', time: false, count: 4, average: null, median: null },
  { metric: 'conversations_reopened', counted_by: 'reopened', time: false, count: 0, average: null, median: null },
  { metric: 'messages_received', counted_by: 'message', time: false, count: 30, average: null, median: null },
  { metric: 'messages_sent', counted_by: 'message', time: false, count: 25, average: null, median: null },
  {
    metric: 'first_response_time',
    counted_by: 'replied',
    time: true,
    count: firstReply === null ? 0 : 5,
    average: firstReply,
    median: firstReply === null ? null : 60,
  },
  { metric: 'resolution_time', counted_by: 'resolved', time: true, count: 0, average: null, median: null },
  { metric: 'customer_waiting_time', counted_by: 'replied', time: true, count: 0, average: null, median: null },
];

const SUMMARY = {
  range: { from: '2026-11-20', to: '2026-12-19' },
  previous_range: { from: '2026-10-21', to: '2026-11-19' },
  time_zone: 'UTC',
  updated_at: new Date().toISOString(),
  current: cards(12, 150),
  previous: cards(10, 300),
};

function base(role: 'admin' | 'agent') {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/tenant', () =>
      HttpResponse.json({ id: ACME, name: 'Acme', default_locale: 'es', time_zone: 'UTC', version: 1, my_role: role }),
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

describe('reports (spec 0033)', () => {
  it('shows the live numbers, the cards with their change and the chart', async () => {
    let asked: URLSearchParams | undefined;
    server.use(
      ...base('admin'),
      http.get('*/api/v1/reports/live', () =>
        HttpResponse.json({ open: 7, unattended: 3, unassigned: 2, pending: 1, snoozed: 0 }),
      ),
      http.get('*/api/v1/reports/summary', ({ request }) => {
        asked = new URL(request.url).searchParams;
        return HttpResponse.json(SUMMARY);
      }),
      http.get('*/api/v1/reports/series', () =>
        HttpResponse.json({
          range: SUMMARY.range,
          metric: 'conversations_created',
          group_by: 'day',
          points: [
            { start: '2026-12-18', count: 5, average: null },
            { start: '2026-12-19', count: 7, average: null },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/reports');
    expect(await screen.findByRole('heading', { name: 'Informes', level: 1 })).toBeInTheDocument();
    const now = screen.getByRole('region', { name: 'Ahora' });
    await waitFor(() => expect(within(now).getByText('7')).toBeInTheDocument());
    // 12 created against 10: +20 %, and a first reply twice as fast.
    const created = await screen.findByRole('button', { name: /Conversaciones nuevas/ });
    expect(within(created).getByText('12')).toBeInTheDocument();
    expect(within(created).getByText(/frente al periodo anterior/)).toHaveTextContent('+20');
    const first = screen.getByRole('button', { name: /Primera respuesta/ });
    expect(within(first).getByText('2 min')).toBeInTheDocument();
    expect(within(first).getByText('Mediana 1 min')).toBeInTheDocument();
    expect(await screen.findByRole('img', { name: 'Gráfico de Conversaciones nuevas' })).toBeInTheDocument();
    expect(asked?.get('from')).toBeTruthy();
    expect(asked?.get('business_hours')).toBeNull();

    await user.click(screen.getByRole('checkbox', { name: 'Solo horario laboral' }));
    await waitFor(() => expect(asked?.get('business_hours')).toBe('true'));
  });

  it('lists the agents and says when a report took too long', async () => {
    server.use(
      ...base('admin'),
      http.get('*/api/v1/reports/live/agents', () =>
        HttpResponse.json({ items: [{ user_id: AGENT, name: 'Ana', presence: 'online', open: 4, unattended: 1 }] }),
      ),
      http.get('*/api/v1/reports/agents', () =>
        HttpResponse.json({ code: 'report_timeout', title: 'timeout', status: 503 }, { status: 503 }),
      ),
    );
    renderApp('/reports?tab=agents');
    expect(await screen.findByText('En línea')).toBeInTheDocument();
    expect(await screen.findByRole('alert')).toHaveTextContent('Tardó demasiado');
  });

  it('shows what the AI assistant did, with the inbox filter and without the agent one', async () => {
    let asked: URLSearchParams | undefined;
    server.use(
      ...base('admin'),
      http.get('*/api/v1/reports/assistant', ({ request }) => {
        asked = new URL(request.url).searchParams;
        return HttpResponse.json({
          range: { from: '2026-11-26', to: '2026-12-25' },
          time_zone: 'UTC',
          attended: 10,
          handed_off: 4,
          reasons: [
            { reason: 'no_answer', count: 3 },
            { reason: 'asked_human', count: 1 },
          ],
          taken_over: 1,
          without_handoff: 5,
        });
      }),
    );
    renderApp('/reports?tab=assistant');
    const strip = await screen.findByRole('region', { name: 'Asistente de IA' });
    expect(within(strip).getByText('Atendidas por IA').nextSibling).toHaveTextContent('10');
    expect(within(strip).getByText('Sin traspaso').nextSibling).toHaveTextContent('5');
    expect(within(strip).getByText('Traspasadas').nextSibling).toHaveTextContent('4');
    expect(within(strip).getByText('Tomadas por una persona').nextSibling).toHaveTextContent('1');
    expect(screen.getByText(/Sin traspaso: 50 %\. Traspasadas: 40 %\./)).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'La base no tenía la respuesta' }).nextSibling).toHaveTextContent('3');
    expect(screen.getByRole('cell', { name: 'El cliente pidió una persona' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Agente')).not.toBeInTheDocument();
    expect(screen.queryByRole('checkbox', { name: 'Solo horario laboral' })).not.toBeInTheDocument();
    expect(asked?.get('from')).toBeTruthy();
    expect(asked?.get('agent_id')).toBeNull();
  });

  it('shows the customer tone by the last reading, without the agent filter (spec 0076)', async () => {
    let asked: URLSearchParams | undefined;
    server.use(
      ...base('admin'),
      http.get('*/api/v1/reports/tone', ({ request }) => {
        asked = new URL(request.url).searchParams;
        return HttpResponse.json({
          range: { from: '2026-11-26', to: '2026-12-25' },
          time_zone: 'UTC',
          conversations: 10,
          groups: [
            { tone: 'urgent', conversations: 1, resolved: 1, reply_seconds: 45 },
            { tone: 'negative', conversations: 2, resolved: 1, reply_seconds: 600 },
            { tone: 'neutral', conversations: 3, resolved: 0, reply_seconds: null },
            { tone: 'positive', conversations: 0, resolved: 0, reply_seconds: null },
            { tone: 'unread', conversations: 4, resolved: 2, reply_seconds: 120 },
          ],
          priority_raises: 2,
        });
      }),
    );
    renderApp('/reports?tab=tone');
    const strip = await screen.findByRole('region', { name: 'Tono del cliente' });
    expect(within(strip).getByText('Leídas por la IA').nextSibling).toHaveTextContent('6');
    expect(within(strip).getByText('Piden atención').nextSibling).toHaveTextContent('3');
    expect(within(strip).getByText('Prioridades subidas').nextSibling).toHaveTextContent('2');
    const negative = screen.getByRole('cell', { name: 'Negativo' }).parentElement as HTMLElement;
    expect(within(negative).getByText('1 (50 %)')).toBeInTheDocument();
    expect(within(negative).getByText('10 min')).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'Urgente' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Agente')).not.toBeInTheDocument();
    expect(asked?.get('from')).toBeTruthy();
  });

  it('gives an agent their own numbers and no company reports', async () => {
    server.use(
      ...base('agent'),
      http.get('*/api/v1/reports/me', () => HttpResponse.json(SUMMARY)),
    );
    renderApp('/reports/me');
    expect(await screen.findByRole('heading', { name: 'Mis métricas', level: 1 })).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: /Resueltas/ })).toBeInTheDocument();
    const nav = screen.getByRole('navigation', { name: /principal/i });
    expect(within(nav).getByRole('link', { name: 'Mis métricas' })).toBeInTheDocument();
    // Informes opens the agent's own metrics and the panel has no company report (spec 0087).
    expect(within(nav).getByRole('link', { name: 'Informes' })).toHaveAttribute('href', '/reports/me');
    expect(within(nav).queryByRole('link', { name: 'Resumen' })).not.toBeInTheDocument();
  });
});
