import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { RetentionSection } from './retention-section';

loadLazyTexts();

// Spec 0085: an admin turns the retention on, sees how much would go and confirms.

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const OFF = {
  conversations_days: null,
  files_days: null,
  keep_tag: '',
  version: 0,
  last_run_at: null,
  last_conversations: 0,
  last_files: 0,
};

function wrap() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ContainerProvider container={createContainer()}>
        <RetentionSection />
      </ContainerProvider>
    </QueryClientProvider>,
  );
}

describe('Retención', () => {
  it('counts what would go, asks before it deletes more and saves', async () => {
    const user = userEvent.setup();
    let saved: unknown = null;
    server.use(
      http.get('*/api/v1/privacy/retention', () => HttpResponse.json(OFF)),
      http.post('*/api/v1/privacy/retention/preview', () => HttpResponse.json({ conversations: 12, files: 40 })),
      http.put('*/api/v1/privacy/retention', async ({ request }) => {
        saved = await request.json();
        return HttpResponse.json({ ...OFF, conversations_days: 365, keep_tag: 'legal', version: 1 });
      }),
    );
    wrap();
    await user.click(await screen.findByRole('checkbox', { name: 'Borrar las conversaciones resueltas hace más de' }));
    await user.type(screen.getByRole('textbox', { name: 'Etiqueta que conserva' }), 'legal');
    await user.click(screen.getByRole('button', { name: 'Ver cuánto se borraría' }));
    expect(await screen.findByText('Hoy se borrarían 12 conversaciones y 40 archivos.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Guardar retención' }));
    await user.click(await screen.findByRole('button', { name: 'Guardar y borrar' }));
    await waitFor(() =>
      expect(saved).toEqual({ conversations_days: 365, files_days: null, keep_tag: 'legal', version: 0 }),
    );
  });

  it('refuses days out of range before asking', async () => {
    const user = userEvent.setup();
    server.use(http.get('*/api/v1/privacy/retention', () => HttpResponse.json({ ...OFF, files_days: 30, version: 2 })));
    wrap();
    const days = await screen.findByRole('spinbutton', { name: 'Días desde que llegó o salió el archivo' });
    await user.clear(days);
    await user.type(days, '3');
    expect(screen.getByText('Entre 7 y 3650 días.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Guardar retención' })).toBeDisabled();
  });
});
