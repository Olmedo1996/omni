import { getGetMeMockHandler } from '@omni/api-client/msw';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';
import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

import { InboxCsatSettings } from './inbox-csat-settings';

// Spec 0042 in the panel: an admin turns the survey on for an inbox, the customer rates the
// conversation from the link, and the reports show the score and the answers.

const TOKEN = 'a'.repeat(64);
const EXPIRES = '2026-12-31T12:00:00Z';

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function wrap(children: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ContainerProvider container={createContainer()}>{children}</ContainerProvider>
    </QueryClientProvider>,
  );
}

const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const U1 = '0193a6a4-0000-7000-8000-0000000000a1';

/** What the app shell asks for an admin of Acme. */
function shell() {
  return [
    realtimeHandler,
    getGetMeMockHandler({
      id: '0193a6a4-0000-7000-8000-000000000002',
      email: 'bruno@example.com',
      display_name: 'Bruno Díaz',
      locale: 'es' as const,
      time_zone: 'UTC',
      email_verified: true,
    }),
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
          { user_id: U1, email: 'carla@example.com', display_name: 'Carla Ruiz', role: 'agent', joined_at: EXPIRES },
        ],
      }),
    ),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
  ];
}

const unauthenticated = http.get('*/api/v1/me', () =>
  HttpResponse.json({ code: 'unauthenticated', status: 401 }, { status: 401 }),
);

describe('the survey page (spec 0042 §6)', () => {
  it('asks for a face, saves the answer with its comment and lets the customer change it', async () => {
    const answers: unknown[] = [];
    let response: Record<string, unknown> | null = null;
    server.use(
      unauthenticated,
      http.get(`*/api/public/v1/surveys/${TOKEN}`, () =>
        HttpResponse.json({ company: 'Acme', open: true, expires_at: EXPIRES, response }),
      ),
      http.put(`*/api/public/v1/surveys/${TOKEN}`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        answers.push(body);
        response = { ...body, created_at: EXPIRES, updated_at: EXPIRES };
        return HttpResponse.json({ company: 'Acme', open: true, expires_at: EXPIRES, response });
      }),
    );
    const user = userEvent.setup();
    renderApp(`/survey/${TOKEN}`);
    const group = await screen.findByRole('group', { name: '¿Cómo te atendió Acme?' });
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    expect(await screen.findByText('Elige una calificación.')).toBeInTheDocument();
    expect(answers).toHaveLength(0);

    await user.click(within(group).getByRole('radio', { name: 'Bien' }));
    await user.type(screen.getByLabelText('Cuéntanos más (opcional)'), 'Muy rápidos');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(answers).toEqual([{ rating: 4, comment: 'Muy rápidos' }]));
    expect(await screen.findByRole('heading', { name: '¡Gracias por tu respuesta!' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Cambiar mi respuesta' }));
    const again = await screen.findByRole('group', { name: '¿Cómo te atendió Acme?' });
    expect(within(again).getByRole('radio', { name: 'Bien' })).toBeChecked();
    await user.click(within(again).getByRole('radio', { name: 'Excelente' }));
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(answers).toHaveLength(2));
    expect(answers[1]).toEqual({ rating: 5, comment: 'Muy rápidos' });
  });

  it('says when the survey is closed or the link is wrong', async () => {
    server.use(
      unauthenticated,
      http.get(`*/api/public/v1/surveys/${TOKEN}`, () =>
        HttpResponse.json({ company: 'Acme', open: false, expires_at: EXPIRES, response: null }),
      ),
      http.get('*/api/public/v1/surveys/bad', () =>
        HttpResponse.json({ code: 'not_found', status: 404 }, { status: 404 }),
      ),
    );
    renderApp(`/survey/${TOKEN}`);
    expect(await screen.findByText('Esta encuesta ya no recibe respuestas.')).toBeInTheDocument();
  });

  it('says the link is wrong for an unknown survey', async () => {
    server.use(
      unauthenticated,
      http.get('*/api/public/v1/surveys/bad', () =>
        HttpResponse.json({ code: 'not_found', status: 404 }, { status: 404 }),
      ),
    );
    renderApp('/survey/bad');
    expect(await screen.findByText('No encontramos esta encuesta. Revisa el enlace.')).toBeInTheDocument();
  });
});

describe('the survey of an inbox (spec 0042 §6)', () => {
  it('turns it on with a tag rule and checks the tags first', async () => {
    const saved: Record<string, unknown>[] = [];
    server.use(
      http.get('*/api/v1/inboxes/i1/csat', () =>
        HttpResponse.json({ enabled: false, message: '', window_days: 7, tag_rule: 'none', tags: [], version: 0 }),
      ),
      http.put('*/api/v1/inboxes/i1/csat', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        saved.push(body);
        return HttpResponse.json({ ...body, version: 1 });
      }),
    );
    const user = userEvent.setup();
    wrap(<InboxCsatSettings inboxId="i1" />);
    await user.click(await screen.findByLabelText('Enviar la encuesta al resolver'));
    await user.type(screen.getByLabelText('Texto de la encuesta'), '¿Qué tal te fue?');
    expect(screen.getByText('Así la ve el cliente').parentElement).toHaveTextContent('¿Qué tal te fue?');
    await user.click(screen.getByLabelText('Qué conversaciones'));
    await user.click(await screen.findByRole('option', { name: 'Solo con alguna de estas etiquetas' }));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Escribe al menos una etiqueta.')).toBeInTheDocument();
    expect(saved).toHaveLength(0);

    await user.type(screen.getByLabelText('Etiquetas'), 'VIP, ventas');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toEqual({
      enabled: true,
      message: '¿Qué tal te fue?',
      window_days: 7,
      tag_rule: 'any',
      tags: ['vip', 'ventas'],
      version: 0,
    });
    expect(await screen.findByText('Encuesta guardada.')).toBeInTheDocument();
  });
});

describe('the satisfaction report (spec 0042 §6)', () => {
  it('shows the score, the response rate, the distribution and the answers by rating', async () => {
    const asked: string[] = [];
    server.use(
      ...shell(),
      http.get('*/api/v1/reports/csat', () =>
        HttpResponse.json({
          sent: 10,
          responses: 4,
          satisfied: 3,
          score: 75,
          response_rate: 40,
          by_rating: [1, 0, 0, 1, 2],
        }),
      ),
      http.get('*/api/v1/reports/csat/responses', ({ request }) => {
        const rating = new URL(request.url).searchParams.get('rating') ?? 'any';
        asked.push(rating);
        const line = {
          survey_id: `s${rating}`,
          conversation_id: 'c1',
          conversation_number: 7,
          contact_name: 'Ana López',
          assignee_id: U1,
          sent_at: '2026-12-20T10:00:00Z',
          rating: rating === 'any' ? 5 : Number(rating),
          comment: rating === 'any' ? 'Excelente atención' : '',
          responded_at: '2026-12-20T11:00:00Z',
        };
        return HttpResponse.json({ items: [line], next_cursor: null });
      }),
    );
    const user = userEvent.setup();
    renderApp('/reports?tab=csat');
    const section = await screen.findByRole('region', { name: 'Satisfacción' });
    expect(await within(section).findByText('75 %')).toBeInTheDocument();
    expect(within(section).getByText('40 %')).toBeInTheDocument();
    expect(within(section).getByText('4 de 10 encuestas enviadas.')).toBeInTheDocument();
    expect(await within(section).findByText('Excelente atención')).toBeInTheDocument();
    expect(within(section).getByText('Carla Ruiz')).toBeInTheDocument();

    await user.selectOptions(within(section).getByLabelText('Calificación'), '1');
    expect(await within(section).findByText('Sin comentario')).toBeInTheDocument();
    expect(asked).toEqual(['any', '1']);
  });
});
