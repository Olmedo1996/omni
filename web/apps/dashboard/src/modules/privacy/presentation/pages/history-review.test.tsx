import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';

import { HistoryReviewSection } from './history-review';

// Spec 0066 §4.6: an admin starts a review of the history after a confirmation, sees how far it
// went and how many messages changed.

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function review(over: Record<string, unknown> = {}) {
  return {
    id: '0193a6a4-0000-7000-8000-0000000000f1',
    status: 'running',
    stage: 'receipts',
    scanned: 500,
    changed: 2,
    changed_other: 0,
    created_at: '2026-12-28T10:00:00Z',
    updated_at: '2026-12-28T10:00:05Z',
    ...over,
  };
}

function wrap() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ContainerProvider container={createContainer()}>
        <HistoryReviewSection />
      </ContainerProvider>
    </QueryClientProvider>,
  );
}

describe('Revisar el historial', () => {
  it('starts after the confirmation and shows the progress, then the result', async () => {
    const user = userEvent.setup();
    let started = false;
    let polls = 0;
    server.use(
      http.get('*/api/v1/privacy/history-review', () => {
        if (!started) return HttpResponse.json({});
        polls++;
        return HttpResponse.json({
          review: polls > 1 ? review({ status: 'done', stage: 'done', changed: 3, changed_other: 1 }) : review(),
        });
      }),
      http.post('*/api/v1/privacy/history-review', () => {
        started = true;
        return HttpResponse.json(review({ stage: 'messages', scanned: 0, changed: 0 }), { status: 202 });
      }),
    );
    wrap();
    const button = await screen.findByRole('button', { name: 'Revisar el historial' });
    await waitFor(() => expect(button).toBeEnabled());
    await user.click(button);
    expect(await screen.findByText(/no se puede deshacer/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Revisar' }));
    expect(await screen.findByRole('progressbar', { name: 'Avance de la revisión' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Revisar el historial' })).toBeDisabled();
    expect(
      await screen.findByText(
        'Revisión terminada: se ocultaron datos en 3 mensajes y en 1 registros más.',
        {},
        { timeout: 6000 },
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Revisar el historial' })).toBeEnabled();
  });

  it('says so when a review is already running', async () => {
    const user = userEvent.setup();
    server.use(
      http.get('*/api/v1/privacy/history-review', () => HttpResponse.json({})),
      http.post('*/api/v1/privacy/history-review', () =>
        HttpResponse.json(
          { type: 'about:blank', title: 'x', status: 409, code: 'review_running', instance: '/x', request_id: 'r' },
          { status: 409, headers: { 'Content-Type': 'application/problem+json' } },
        ),
      ),
    );
    wrap();
    const button = await screen.findByRole('button', { name: 'Revisar el historial' });
    await waitFor(() => expect(button).toBeEnabled());
    await user.click(button);
    await user.click(await screen.findByRole('button', { name: 'Revisar' }));
    expect(await screen.findByText('Ya hay una revisión en marcha.')).toBeInTheDocument();
  });
});
