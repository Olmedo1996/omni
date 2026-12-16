import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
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

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function backend(put: (status: string) => Response) {
  const sent: unknown[] = [];
  server.use(
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/me/sessions', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/me/availability', () => HttpResponse.json({ status: 'online' })),
    http.put('*/api/v1/me/availability', async ({ request }) => {
      const body = (await request.json()) as { status: string };
      sent.push(body);
      return put(body.status);
    }),
  );
  return sent;
}

describe('availability in the user menu (spec 0027 §9)', () => {
  it('shows the current one and changes it', async () => {
    const sent = backend((status) => HttpResponse.json({ status }));
    renderApp('/settings/profile');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Ana, En línea' }));
    expect(screen.getByRole('menuitemradio', { name: 'En línea' })).toBeChecked();
    await user.click(screen.getByRole('menuitemradio', { name: 'Ocupado' }));
    await waitFor(() => expect(sent).toEqual([{ status: 'busy' }]));
    expect(await screen.findByRole('button', { name: 'Ana, Ocupado' })).toBeInTheDocument();
  });

  it('puts the previous one back and says so when it cannot be saved', async () => {
    backend(() =>
      HttpResponse.json(
        { type: 'about:blank', title: 'x', status: 503, code: 'unavailable', instance: '/x', request_id: 'r' },
        { status: 503, headers: { 'Content-Type': 'application/problem+json' } },
      ),
    );
    renderApp('/settings/profile');
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Ana, En línea' }));
    await user.click(screen.getByRole('menuitemradio', { name: 'Desconectado' }));
    expect(await screen.findByText('No se pudo cambiar la disponibilidad. Inténtalo de nuevo.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Ana, En línea' })).toBeInTheDocument();
  });
});
