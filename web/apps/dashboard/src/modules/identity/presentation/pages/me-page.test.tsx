import { getGetMeMockHandler } from '@omni/api-client/msw';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';

import { MePage } from './me-page';

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function problem(status: number, title: string) {
  return HttpResponse.json(
    { type: 'about:blank', title, status },
    {
      status,
      headers: { 'Content-Type': 'application/problem+json' },
    },
  );
}

function renderMe() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
  return render(
    <ContainerProvider container={createContainer()}>
      <QueryClientProvider client={client}>
        <MePage />
      </QueryClientProvider>
    </ContainerProvider>,
  );
}

// Full slice: page → hook → use case → HTTP adapter → generated client, with MSW at the network edge.
describe('MePage', () => {
  it('greets the user', async () => {
    server.use(
      getGetMeMockHandler({
        id: '0193a6a4-0000-7000-8000-000000000001',
        email: 'dev@omni.local',
        display_name: 'Dev',
        locale: 'es',
        time_zone: 'UTC',
        email_verified: true,
      }),
    );
    renderMe();
    expect(await screen.findByRole('heading', { name: 'Hola, Dev' })).toBeInTheDocument();
    expect(screen.getByText('dev@omni.local')).toBeInTheDocument();
  });

  it('says the user is not signed in on 401', async () => {
    server.use(http.get('*/api/v1/me', () => problem(401, 'Unauthorized')));
    renderMe();
    expect(await screen.findByText('No has iniciado sesión')).toBeInTheDocument();
  });

  it('shows an error with a keyboard-accessible retry that recovers', async () => {
    server.use(http.get('*/api/v1/me', () => problem(503, 'Service Unavailable')));
    renderMe();
    expect(await screen.findByText('No se pudo conectar con el servidor')).toBeInTheDocument();

    server.use(
      getGetMeMockHandler({
        id: '0193a6a4-0000-7000-8000-000000000001',
        email: 'dev@omni.local',
        display_name: 'Dev',
        locale: 'es',
        time_zone: 'UTC',
        email_verified: true,
      }),
    );
    const user = userEvent.setup();
    await user.tab();
    expect(screen.getByRole('button', { name: 'Reintentar' })).toHaveFocus();
    await user.keyboard('{Enter}');

    expect(await screen.findByRole('heading', { name: 'Hola, Dev' })).toBeInTheDocument();
  });

  it('shows an error on a 200 with an unexpected body', async () => {
    server.use(http.get('*/api/v1/me', () => HttpResponse.json({})));
    renderMe();
    expect(await screen.findByText('No se pudo conectar con el servidor')).toBeInTheDocument();
  });

  it('shows an error when the network fails', async () => {
    server.use(http.get('*/api/v1/me', () => HttpResponse.error()));
    renderMe();
    expect(await screen.findByRole('button', { name: 'Reintentar' })).toBeInTheDocument();
  });
});
