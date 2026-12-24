import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';

import { ComposerAiMenu } from '@/modules/ai';
import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';

import { Composer } from './composer';

// Spec 0040 §9: the composer's IA menu writes nothing by itself; its proposal waits in a panel.

const SUMMARY = {
  enabled: true,
  month: '2026-12',
  spent_usd: 0,
  monthly_budget_usd: null,
  budget_reached: false,
  features: { rewrite: true, summary: true, reply: true, classify: false, embedding: false },
  daily_cap: 0,
  used_today: 0,
};

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const send = vi.fn(() => Promise.resolve({}));
  render(
    <QueryClientProvider client={qc}>
      <ContainerProvider container={createContainer()}>
        <Composer
          lastSeenSeq={1}
          disabledHint={null}
          send={send}
          aiMenu={(p) => <ComposerAiMenu conversationId="c1" {...p} />}
        />
      </ContainerProvider>
    </QueryClientProvider>,
  );
  return { box: () => screen.getByRole('textbox', { name: 'Escribe tu respuesta' }) as HTMLTextAreaElement, send };
}

describe('AI in the composer (spec 0040 §9)', () => {
  it('rewrites the draft and inserts the proposal below without sending', async () => {
    const asked: Record<string, unknown>[] = [];
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.post('*/api/v1/conversations/c1/ai/rewrite', async ({ request }) => {
        asked.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({ text: 'Hola, ¡gracias por escribir!' });
      }),
    );
    const user = userEvent.setup();
    const { box, send } = setup();
    await user.type(box(), 'hola');
    await user.click(await screen.findByRole('button', { name: 'IA' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Más amable' }));
    expect(await screen.findByTestId('ai-proposal')).toHaveTextContent('Hola, ¡gracias por escribir!');
    expect(asked[0]).toMatchObject({ text: 'hola', style: 'friendly' });
    expect(asked[0]?.request_id).toEqual(expect.any(String));

    await user.click(screen.getByRole('button', { name: 'Insertar debajo' }));
    await waitFor(() => expect(box()).toHaveValue('hola\n\nHola, ¡gracias por escribir!'));
    expect(screen.queryByTestId('ai-proposal')).not.toBeInTheDocument();
    expect(send).not.toHaveBeenCalled();
  });

  it('suggests a reply with an empty box and says why the provider failed', async () => {
    let fail = true;
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.post('*/api/v1/conversations/c1/ai/reply', () =>
        fail
          ? HttpResponse.json(
              { code: 'ai_provider_error', title: 'x', status: 424, meta: { reason: 'invalid_key' } },
              { status: 424, headers: { 'Content-Type': 'application/problem+json' } },
            )
          : HttpResponse.json({
              text: 'Ya lo reviso.',
              sources: [
                { source_id: 's1', kind: 'faq', title: '¿Qué hago si mi pedido no llegó?' },
                { source_id: 's2', kind: 'page', title: 'Envíos', url: 'https://tienda.example/envios' },
              ],
            }),
      ),
    );
    const user = userEvent.setup();
    const { box } = setup();
    await user.click(await screen.findByRole('button', { name: 'IA' }));
    expect(screen.getByRole('menuitem', { name: 'Más amable' })).toHaveAttribute('aria-disabled', 'true');
    await user.click(screen.getByRole('menuitem', { name: 'Sugerir respuesta' }));
    expect(await screen.findByText(/la clave del proveedor no es válida/)).toBeInTheDocument();

    fail = false;
    await user.click(await screen.findByRole('button', { name: 'IA' }));
    await user.click(screen.getByRole('menuitem', { name: 'Sugerir respuesta' }));
    // The pieces of the knowledge base the reply leaned on (spec 0041); a page is a link.
    const sources = await screen.findByTestId('ai-sources');
    expect(sources).toHaveTextContent('Fuentes: ¿Qué hago si mi pedido no llegó? · Envíos');
    expect(within(sources).getByRole('link', { name: 'Envíos' })).toHaveAttribute(
      'href',
      'https://tienda.example/envios',
    );
    await user.click(await screen.findByRole('button', { name: 'Usar' }));
    await waitFor(() => expect(box()).toHaveValue('Ya lo reviso.'));
  });

  it('shows no IA button when no agent action has a model', async () => {
    server.use(
      http.get('*/api/v1/ai/usage/summary', () =>
        HttpResponse.json({ ...SUMMARY, features: { ...SUMMARY.features, rewrite: false, reply: false } }),
      ),
    );
    setup();
    await new Promise((r) => setTimeout(r, 100));
    expect(screen.queryByRole('button', { name: 'IA' })).not.toBeInTheDocument();
  });
});
