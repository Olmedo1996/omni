import { getGetMeMockHandler } from '@omni/api-client/msw';
import { fireEvent, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0060 §9 in the panel: the board with its totals, moving a card with the keyboard, losing a
// deal asks its reason, a new deal from the board, the stages in Settings and the contact's deals.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const PIPELINE = '0193a6a4-0000-7000-8000-0000000d0001';
const NUEVO = '0193a6a4-0000-7000-8000-0000000d0011';
const PROPUESTA = '0193a6a4-0000-7000-8000-0000000d0012';
const GANADA = '0193a6a4-0000-7000-8000-0000000d0013';
const PERDIDA = '0193a6a4-0000-7000-8000-0000000d0014';
const CONTACT = '0193a6a4-0000-7000-8000-0000000c0001';

const stages = [
  { id: NUEVO, name: 'Nuevo', kind: 'open', probability: 10, position: 0 },
  { id: PROPUESTA, name: 'Propuesta', kind: 'open', probability: 50, position: 1 },
  { id: GANADA, name: 'Ganada', kind: 'won', probability: 100, position: 2 },
  { id: PERDIDA, name: 'Perdida', kind: 'lost', probability: 0, position: 3 },
];
const pipeline = {
  id: PIPELINE,
  name: 'Ventas',
  currency: 'USD',
  is_default: true,
  archived: false,
  version: 1,
  stages,
};

const deal = (n: number, stage: string, amount: number, over: Record<string, unknown> = {}) => ({
  id: `0193a6a4-0000-7000-8000-0000000de00${n}`,
  pipeline_id: PIPELINE,
  stage_id: stage,
  title: `Oportunidad ${n}`,
  contact_id: CONTACT,
  contact_name: 'Beto Ruiz',
  conversation_id: null,
  owner_id: ME.id,
  owner_name: ME.display_name,
  amount_cents: amount,
  expected_close_on: null,
  notes: '',
  status: 'open',
  lost_reason: null,
  closed_at: null,
  version: 1,
  created_at: '2027-01-10T10:00:00Z',
  updated_at: '2027-01-10T10:00:00Z',
  ...over,
});

const column = (stage: (typeof stages)[number], deals: ReturnType<typeof deal>[], weighted = 0) => ({
  stage,
  count: deals.length,
  amount_cents: deals.reduce((n, d) => n + d.amount_cents, 0),
  weighted_cents: weighted,
  deals,
  more: false,
});

const first = deal(1, NUEVO, 5_000);
const board = () => ({
  pipeline,
  columns: [
    column(stages[0] as (typeof stages)[number], [first], 500),
    column(
      stages[1] as (typeof stages)[number],
      [deal(2, PROPUESTA, 10_000), deal(3, PROPUESTA, 20_000), deal(4, PROPUESTA, 30_000)],
      30_000,
    ),
    column(stages[2] as (typeof stages)[number], []),
    column(stages[3] as (typeof stages)[number], []),
  ],
});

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
    http.get('*/api/v1/tenant/members', () =>
      HttpResponse.json({
        items: [
          {
            user_id: ME.id,
            display_name: ME.display_name,
            email: ME.email,
            role: 'admin',
            joined_at: '2026-12-01T10:00:00Z',
          },
        ],
      }),
    ),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/views', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/custom-attributes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
    http.get('*/api/v1/pipelines', () => HttpResponse.json({ items: [pipeline] })),
    http.get(`*/api/v1/pipelines/${PIPELINE}/board`, () => HttpResponse.json(board())),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('Pipeline (spec 0060 §9)', () => {
  it('shows each stage with its count, total and weighted total', async () => {
    server.use(...base());
    renderApp('/sales/pipeline');
    const proposal = await screen.findByRole('region', { name: 'Propuesta' });
    expect(proposal).toHaveTextContent(/3 oportunidades · .*600/);
    expect(proposal).toHaveTextContent(/Ponderado .*300/);
    expect(within(proposal).getAllByTestId('deal-card')).toHaveLength(3);
    // The closing columns start folded, with their count.
    expect(screen.getByRole('button', { name: 'Mostrar Ganada' })).toBeInTheDocument();
  });

  it('moves a card to the next stage with Alt and the right arrow', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.post(`*/api/v1/deals/${first.id}/move`, async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(deal(1, PROPUESTA, 5_000, { version: 2 }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/sales/pipeline');
    const card = (await screen.findAllByTestId('deal-card'))[0] as HTMLElement;
    card.focus();
    await user.keyboard('{Alt>}{ArrowRight}{/Alt}');
    expect(await screen.findByText('Oportunidad 1 pasó a Propuesta.')).toBeInTheDocument();
    expect(sent).toEqual({ stage_id: PROPUESTA, after_id: deal(2, PROPUESTA, 0).id, version: 1 });
  });

  it('asks why a deal was lost and sends the reason', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.get(`*/api/v1/deals/${first.id}`, () => HttpResponse.json(first)),
      http.get(`*/api/v1/deals/${first.id}/events`, () =>
        HttpResponse.json({
          items: [
            {
              id: 'e1',
              kind: 'created',
              from_stage: null,
              to_stage: NUEVO,
              actor_id: ME.id,
              actor_name: ME.display_name,
              at: '2027-01-10T10:00:00Z',
            },
          ],
        }),
      ),
      http.post(`*/api/v1/deals/${first.id}/move`, async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(deal(1, PERDIDA, 5_000, { status: 'lost', lost_reason: 'El precio', version: 2 }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/sales/pipeline');
    await user.click((await screen.findAllByTestId('deal-card'))[0] as HTMLElement);
    expect(await screen.findByText('Bruno Díaz la creó en Nuevo')).toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: 'Marcar perdida' }));
    const ask = await screen.findByRole('dialog', { name: '¿Por qué se perdió?' });
    // Without a reason it says so.
    await user.click(within(ask).getByRole('button', { name: 'Marcar perdida' }));
    expect(within(ask).getByText('Elige o escribe un motivo.')).toBeInTheDocument();
    await user.click(within(ask).getByRole('button', { name: 'El precio' }));
    await user.click(within(ask).getByRole('button', { name: 'Marcar perdida' }));
    await screen.findByRole('dialog', { name: 'Oportunidad 1' });
    expect(sent).toEqual({ stage_id: PERDIDA, lost_reason: 'El precio', version: 1 });
  });

  it('creates a deal with N: title, contact and value', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.get('*/api/v1/contacts', () =>
        HttpResponse.json({
          items: [
            {
              id: CONTACT,
              name: 'Beto Ruiz',
              email: 'beto@example.com',
              phone: null,
              blocked: false,
              deleted: false,
              created_at: '2026-12-01T10:00:00Z',
            },
          ],
          next_cursor: null,
        }),
      ),
      http.post('*/api/v1/deals', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(deal(9, NUEVO, 150_050), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/sales/pipeline');
    await screen.findAllByTestId('deal-card');
    fireEvent.keyDown(document.body, { key: 'n' });
    const form = await screen.findByRole('dialog', { name: 'Nueva oportunidad' });
    await user.click(within(form).getByRole('button', { name: 'Crear oportunidad' }));
    expect(within(form).getByText('Escribe un título.')).toBeInTheDocument();
    expect(within(form).getByText('Elige un contacto.')).toBeInTheDocument();
    await user.type(within(form).getByLabelText('Título'), 'Plan anual');
    await user.type(within(form).getByLabelText('Contacto'), 'Beto');
    await user.click(await within(form).findByRole('button', { name: /Beto Ruiz/ }));
    await user.type(within(form).getByLabelText('Valor'), '1.500,50');
    await user.click(within(form).getByRole('button', { name: 'Crear oportunidad' }));
    expect(await screen.findByText('Oportunidad creada.')).toBeInTheDocument();
    expect(sent).toMatchObject({
      title: 'Plan anual',
      contact_id: CONTACT,
      pipeline_id: PIPELINE,
      stage_id: NUEVO,
      amount_cents: 150_050,
      expected_close_on: null,
    });
    expect(sent).not.toHaveProperty('owner_id');
  });

  it('saves the stages of a pipeline in order with their probability', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.put(`*/api/v1/pipelines/${PIPELINE}/stages`, async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...pipeline, version: 2 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/sales/pipelines');
    await user.click(await screen.findByRole('button', { name: 'Bajar Nuevo' }));
    const probability = screen.getByLabelText('Probabilidad de Propuesta (%)');
    await user.clear(probability);
    await user.type(probability, '40');
    await user.click(screen.getByRole('button', { name: 'Guardar etapas' }));
    expect(await screen.findByText('Embudo guardado.')).toBeInTheDocument();
    expect(sent).toEqual({
      version: 1,
      stages: [
        { id: PROPUESTA, name: 'Propuesta', kind: 'open', probability: 40 },
        { id: NUEVO, name: 'Nuevo', kind: 'open', probability: 10 },
        { id: GANADA, name: 'Ganada', kind: 'won' },
        { id: PERDIDA, name: 'Perdida', kind: 'lost' },
      ],
    });
  });

  it("lists a contact's deals on its page, open first", async () => {
    server.use(
      ...base(),
      http.get(`*/api/v1/contacts/${CONTACT}`, () =>
        HttpResponse.json({
          id: CONTACT,
          name: 'Beto Ruiz',
          email: 'beto@example.com',
          phone: null,
          blocked: false,
          deleted: false,
          created_at: '2026-12-01T10:00:00Z',
          erased: false,
          version: 1,
          identities: [],
          updated_at: '2026-12-01T10:00:00Z',
        }),
      ),
      http.get(`*/api/v1/contacts/${CONTACT}/notes`, () => HttpResponse.json({ items: [], next_cursor: null })),
      http.get(`*/api/v1/contacts/${CONTACT}/history`, () => HttpResponse.json({ items: [], next_cursor: null })),
      http.get(`*/api/v1/contacts/${CONTACT}/deals`, () =>
        HttpResponse.json({
          items: [
            deal(5, GANADA, 9_900, { status: 'won', updated_at: '2027-01-12T10:00:00Z' }),
            deal(6, PROPUESTA, 4_000),
          ],
        }),
      ),
    );
    renderApp(`/contacts/${CONTACT}`);
    const rows = await screen.findAllByTestId('deal-row');
    expect(rows[0]).toHaveTextContent('Oportunidad 6');
    expect(rows[0]).toHaveTextContent(/Propuesta · .*40/);
    expect(rows[1]).toHaveTextContent(/Oportunidad 5.*Ganada/);
    expect(screen.getByRole('button', { name: 'Nueva oportunidad' })).toBeInTheDocument();
  });
});

describe('Pipeline report (spec 0073 §9)', () => {
  const report = (days: number) => ({
    pipeline_id: PIPELINE,
    currency: 'USD',
    days,
    created: 4,
    won: 2,
    won_amount_cents: 17_000,
    lost: 1,
    lost_amount_cents: 30_000,
    won_days: 6.4,
    win_rate: 67,
    stages: [
      { stage_id: NUEVO, name: 'Nuevo', reached: 4, open_count: 2, open_amount_cents: 25_000 },
      { stage_id: PROPUESTA, name: 'Propuesta', reached: 2, open_count: 0, open_amount_cents: 0 },
    ],
    lost_reasons: [
      { reason: 'Precio', count: 1 },
      { reason: '', count: 1 },
    ],
    owners: [
      { owner_id: ME.id, won: 2, won_amount_cents: 17_000, open: 2, open_amount_cents: 25_000 },
      { owner_id: null, won: 0, won_amount_cents: 0, open: 1, open_amount_cents: 100 },
    ],
  });

  it('opens from the board and shows the funnel, the totals, the reasons and the owners', async () => {
    const asked: string[] = [];
    server.use(
      ...base(),
      http.get(`*/api/v1/pipelines/${PIPELINE}/report`, ({ request }) => {
        const days = new URL(request.url).searchParams.get('days') ?? '';
        asked.push(days);
        return HttpResponse.json(report(Number(days)));
      }),
    );
    renderApp('/sales/pipeline');
    await userEvent.click(await screen.findByRole('link', { name: 'Informe' }));
    expect(await screen.findByRole('heading', { name: 'Informe del embudo' })).toBeInTheDocument();
    const summary = await screen.findByRole('region', { name: 'Resumen del período' });
    expect(summary).toHaveTextContent('Creadas4');
    expect(summary).toHaveTextContent(/Ganadas2.*170/);
    expect(summary).toHaveTextContent('67 %');
    expect(summary).toHaveTextContent('Se ganan en 6 días en promedio');
    expect(screen.getByText('2 llegaron (50 %)')).toBeInTheDocument();
    expect(screen.getByText(/2 abiertas hoy, .*250/)).toBeInTheDocument();
    expect(screen.getByText('Precio')).toBeInTheDocument();
    expect(screen.getByText('Sin motivo')).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: ME.display_name })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'Sin responsable' })).toBeInTheDocument();
    expect(asked).toEqual(['30']);
  });

  it('says so when the period has nothing', async () => {
    server.use(
      ...base(),
      http.get(`*/api/v1/pipelines/${PIPELINE}/report`, () =>
        HttpResponse.json({
          ...report(7),
          created: 0,
          won: 0,
          lost: 0,
          won_amount_cents: 0,
          lost_amount_cents: 0,
          win_rate: null,
          stages: [],
          lost_reasons: [],
          owners: [],
        }),
      ),
    );
    renderApp(`/sales/pipeline/${PIPELINE}/report`);
    expect(await screen.findByText('Nada en este período')).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Resumen del período' })).toHaveTextContent('Sin datos');
  });
});
