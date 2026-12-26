import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { FileReading } from '@/modules/ai';
import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';

// Spec 0054 §9: under an audio, its transcript with «Ver más»; «Transcribir» on an audio nobody
// transcribed; the reason of a failure with «Reintentar»; under an image, what it says and
// «Leer imagen»; nothing without a model.

const SUMMARY = {
  enabled: true,
  month: '2026-12',
  spent_usd: 0,
  monthly_budget_usd: null,
  budget_reached: false,
  features: {
    rewrite: false,
    summary: false,
    reply: false,
    copilot: false,
    classify: false,
    embedding: false,
    transcription: true,
    vision: true,
  },
  daily_cap: 0,
  used_today: 0,
};

const reading = (attachment: string, fields: Record<string, unknown>) => ({
  attachment_id: attachment,
  kind: 'transcript',
  status: 'done',
  reason: null,
  text: '',
  language: 'es',
  seconds: 4,
  updated_at: '2026-12-26T10:00:00Z',
  ...fields,
});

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

describe('the transcript of an audio (spec 0054)', () => {
  it('shows the start of a long transcript and the rest on «Ver más»', async () => {
    const long = `Hola, ${'quería saber del pedido '.repeat(20)}gracias.`;
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.get('*/api/v1/conversations/c1/ai/readings', () =>
        HttpResponse.json({ items: [reading('a1', { text: long })] }),
      ),
    );
    const user = userEvent.setup();
    wrap(<FileReading conversationId="c1" attachmentId="a1" fileKind="audio" />);
    expect(await screen.findByText('Transcripción')).toBeInTheDocument();
    expect(screen.queryByText('gracias.', { exact: false })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Ver más' }));
    expect(screen.getByText(long)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Ver menos' })).toHaveAttribute('aria-expanded', 'true');
  });

  it('transcribes on «Transcribir» and shows that it is working', async () => {
    let items: Record<string, unknown>[] = [];
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.get('*/api/v1/conversations/c1/ai/readings', () => HttpResponse.json({ items })),
      http.post('*/api/v1/attachments/a1/reading', () => {
        items = [reading('a1', { status: 'pending', seconds: 0, language: '' })];
        return HttpResponse.json(items[0], { status: 202 });
      }),
    );
    const user = userEvent.setup();
    wrap(<FileReading conversationId="c1" attachmentId="a1" fileKind="audio" />);
    await user.click(await screen.findByRole('button', { name: 'Transcribir' }));
    expect(await screen.findByRole('status')).toHaveTextContent('Transcribiendo…');
  });

  it('says why it failed and tries again', async () => {
    let items: Record<string, unknown>[] = [reading('a1', { status: 'failed', reason: 'quota', text: '' })];
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.get('*/api/v1/conversations/c1/ai/readings', () => HttpResponse.json({ items })),
      http.post('*/api/v1/attachments/a1/reading', () => {
        items = [reading('a1', { status: 'done', text: 'Ya llegó, gracias.' })];
        return HttpResponse.json(items[0], { status: 202 });
      }),
    );
    const user = userEvent.setup();
    wrap(<FileReading conversationId="c1" attachmentId="a1" fileKind="audio" />);
    expect(await screen.findByText('No se pudo transcribir: el proveedor no tiene saldo o cuota.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Reintentar' }));
    expect(await screen.findByText('Ya llegó, gracias.')).toBeInTheDocument();
  });

  it('shows nothing when the company has no transcription model', async () => {
    let asked = false;
    server.use(
      http.get('*/api/v1/ai/usage/summary', () =>
        HttpResponse.json({ ...SUMMARY, features: { ...SUMMARY.features, transcription: false } }),
      ),
      http.get('*/api/v1/conversations/c1/ai/readings', () => {
        asked = true;
        return HttpResponse.json({ items: [] });
      }),
    );
    const { container } = wrap(<FileReading conversationId="c1" attachmentId="a1" fileKind="audio" />);
    await waitFor(() => expect(container).toBeEmptyDOMElement());
    expect(screen.queryByRole('button', { name: 'Transcribir' })).not.toBeInTheDocument();
    expect(asked).toBe(false);
  });

  it('reads an image on «Leer imagen» and shows its text', async () => {
    let items: Record<string, unknown>[] = [];
    let asked: unknown = null;
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.get('*/api/v1/conversations/c1/ai/readings', () => HttpResponse.json({ items })),
      http.post('*/api/v1/attachments/p1/reading', async ({ request }) => {
        asked = await request.json();
        items = [reading('p1', { kind: 'image', text: 'Comprobante de transferencia\nMonto: 15.000' })];
        return HttpResponse.json(items[0], { status: 202 });
      }),
    );
    const user = userEvent.setup();
    wrap(<FileReading conversationId="c1" attachmentId="p1" fileKind="image" />);
    await user.click(await screen.findByRole('button', { name: 'Leer imagen' }));
    expect(await screen.findByText('Texto de la imagen')).toBeInTheDocument();
    expect(screen.getByText(/Monto: 15\.000/)).toBeInTheDocument();
    expect(asked).toEqual({ kind: 'image' });
  });

  it('says why an image could not be read', async () => {
    server.use(
      http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
      http.get('*/api/v1/conversations/c1/ai/readings', () =>
        HttpResponse.json({ items: [reading('p1', { kind: 'image', status: 'failed', reason: 'timeout' })] }),
      ),
    );
    wrap(<FileReading conversationId="c1" attachmentId="p1" fileKind="image" />);
    expect(await screen.findByText('No se pudo leer la imagen: el proveedor tardó demasiado.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reintentar' })).toBeInTheDocument();
  });

  it('shows nothing under a document', async () => {
    server.use(http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)));
    const { container } = wrap(<FileReading conversationId="c1" attachmentId="d1" fileKind="document" />);
    await waitFor(() => expect(container).toBeEmptyDOMElement());
  });
});
