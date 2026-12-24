import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';

import { ConversationCopilot, ConversationFaqButton } from '@/modules/ai';
import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';

import { offerToComposer, useComposerOffer } from '../hooks/composer-offer';
import { Composer } from './composer';

// Spec 0041 §9: the copilot answers with its sources; «Usar» proposes the answer in the composer,
// which writes nothing by itself. «Crear FAQ con IA» saves only what the person reviewed.

const SUMMARY = {
  enabled: true,
  month: '2026-12',
  spent_usd: 0,
  monthly_budget_usd: null,
  budget_reached: false,
  features: { rewrite: false, summary: false, reply: true, copilot: false, classify: false, embedding: false },
  daily_cap: 0,
  used_today: 0,
};

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function OfferedComposer({ send }: { send: () => Promise<unknown> }) {
  const offer = useComposerOffer('c1');
  return <Composer lastSeenSeq={1} disabledHint={null} send={send} offer={offer} />;
}

function wrap(children: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ContainerProvider container={createContainer()}>{children}</ContainerProvider>
    </QueryClientProvider>,
  );
}

describe('the copilot of a conversation (spec 0041)', () => {
  it('starts from a starter, cites its sources and offers the answer to the composer', async () => {
    const turns: Record<string, unknown>[] = [];
    const asked: Record<string, unknown>[] = [];
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.get('*/api/v1/conversations/c1/copilot', () => HttpResponse.json({ items: turns })),
      http.post('*/api/v1/conversations/c1/copilot', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        asked.push(body);
        const sources = [{ source_id: 's1', kind: 'faq', title: '¿Hacen envíos a Córdoba?' }];
        turns.push(
          { id: 't1', role: 'user', content: body.message, sources: [], created_at: '2026-12-24T10:00:00Z' },
          { id: 't2', role: 'assistant', content: 'Sí, en 48 h.', sources, created_at: '2026-12-24T10:00:01Z' },
        );
        return HttpResponse.json({ text: 'Sí, en 48 h.', sources });
      }),
      http.delete('*/api/v1/conversations/c1/copilot', () => {
        turns.length = 0;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const send = vi.fn(() => Promise.resolve({}));
    const user = userEvent.setup();
    wrap(
      <>
        <ConversationCopilot
          conversationId="c1"
          onUse={(text, sources) => offerToComposer('c1', text, sources)}
          frame={(body) => <section aria-label="Copiloto">{body}</section>}
        />
        <OfferedComposer send={send} />
      </>,
    );
    expect(await screen.findByText('Hecho por IA: revísalo antes de usarlo.')).toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: 'Sugerir respuesta' }));
    const answer = await screen.findByTestId('copilot-answer');
    expect(answer).toHaveTextContent('Sí, en 48 h.');
    expect(within(answer).getByTestId('copilot-sources')).toHaveTextContent('¿Hacen envíos a Córdoba?');
    expect(asked[0]).toMatchObject({ message: 'Sugiere una respuesta para el cliente.' });
    expect(asked[0]?.request_id).toEqual(expect.any(String));

    await user.click(within(answer).getByRole('button', { name: 'Usar' }));
    expect(await screen.findByTestId('ai-proposal')).toHaveTextContent('Sí, en 48 h.');
    expect(screen.getByTestId('ai-sources')).toHaveTextContent('¿Hacen envíos a Córdoba?');
    const proposal = screen.getByTestId('ai-proposal').closest('section') as HTMLElement;
    await user.click(within(proposal).getByRole('button', { name: 'Usar' }));
    await waitFor(() =>
      expect(screen.getByRole('textbox', { name: 'Escribe tu respuesta' })).toHaveValue('Sí, en 48 h.'),
    );
    expect(send).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Nuevo chat' }));
    expect(
      await screen.findByText('Pregúntale sobre esta conversación o la base de conocimiento.'),
    ).toBeInTheDocument();
  });

  it('shows nothing when the company has no model for it', async () => {
    server.use(
      http.get('*/api/v1/ai/usage/summary', () =>
        HttpResponse.json({ ...SUMMARY, features: { ...SUMMARY.features, reply: false } }),
      ),
    );
    wrap(
      <ConversationCopilot
        conversationId="c1"
        onUse={vi.fn()}
        frame={(body) => <section aria-label="Copiloto">{body}</section>}
      />,
    );
    await waitFor(() => expect(screen.queryByTestId('copilot')).not.toBeInTheDocument());
    expect(screen.queryByRole('region', { name: 'Copiloto' })).not.toBeInTheDocument();
  });

  it('saves the FAQ the person reviewed', async () => {
    const saved: Record<string, unknown>[] = [];
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.post('*/api/v1/conversations/c1/ai/faq', () =>
        HttpResponse.json({ question: '¿Hacen envíos a Córdoba?', answer: 'Sí, en 48 h.' }),
      ),
      http.post('*/api/v1/knowledge/sources', async ({ request }) => {
        saved.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json(
          { id: 'k1', kind: 'faq', title: 'x', body: 'y', url: '', status: 'published', version: 1 },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    wrap(<ConversationFaqButton conversationId="c1" canCreate />);
    await user.click(await screen.findByRole('button', { name: 'Crear FAQ con IA' }));
    const question = await screen.findByRole('textbox', { name: 'Pregunta' });
    expect(question).toHaveValue('¿Hacen envíos a Córdoba?');
    await user.clear(question);
    await user.type(question, '¿Envían a Córdoba?');
    await user.click(screen.getByRole('button', { name: 'Guardar FAQ' }));
    expect(await screen.findByText('FAQ guardada en la base de conocimiento.')).toBeInTheDocument();
    expect(saved[0]).toMatchObject({ kind: 'faq', title: '¿Envían a Córdoba?', body: 'Sí, en 48 h.', publish: true });
  });

  it('has no FAQ button for who cannot manage the base', async () => {
    server.use(http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)));
    wrap(<ConversationFaqButton conversationId="c1" canCreate={false} />);
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole('button', { name: 'Crear FAQ con IA' })).not.toBeInTheDocument();
  });
});
