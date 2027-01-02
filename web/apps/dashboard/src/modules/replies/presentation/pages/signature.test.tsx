import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0080: the signature in the profile and below a reply in the composer.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana Gómez',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const conv = {
  id: 'k1',
  number: 7,
  inbox_id: 'i1',
  contact_id: 'p1',
  status: 'open',
  assignee_id: ME.id,
  last_seq: 1,
  unread: false,
  version: 3,
  last_activity_at: '2026-12-10T10:00:00Z',
  created_at: '2026-12-10T09:00:00Z',
};

function base(signature: { body: string; default_on: string }) {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/me/signature', () => HttpResponse.json(signature)),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv] })),
    http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv)),
    http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
    http.get('*/api/v1/replies', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/macros', () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('signature (spec 0080)', () => {
  it('goes below a reply when it starts on, and not once the person turns it off', async () => {
    const sent: { body?: string }[] = [];
    server.use(
      ...base({ body: 'Ana Gómez\nSoporte · Acme', default_on: 'all' }),
      http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
        sent.push((await request.json()) as { body?: string });
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    const toggle = await screen.findByRole('button', { name: 'Firmar' });
    expect(toggle).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('region', { name: 'Firma que se agrega' })).toHaveTextContent('Soporte · Acme');

    await user.type(box, 'Ya salió tu pedido');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]?.body).toBe('Ya salió tu pedido\n\nAna Gómez\nSoporte · Acme');

    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-pressed', 'false');
    expect(screen.queryByRole('region', { name: 'Firma que se agrega' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(sent).toHaveLength(2));
    expect(sent[1]?.body).toBe('Ya salió tu pedido');
  });

  it('starts off outside mail inboxes with the default, and never shows in a note', async () => {
    server.use(...base({ body: 'Ana', default_on: 'email' }));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const toggle = await screen.findByRole('button', { name: 'Firmar' });
    expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await user.click(screen.getByRole('button', { name: 'Nota' }));
    expect(screen.queryByRole('button', { name: 'Firmar' })).not.toBeInTheDocument();
  });

  it('is saved from the profile and taken off when left blank', async () => {
    const saved: unknown[] = [];
    server.use(
      ...base({ body: '', default_on: 'email' }),
      http.put('*/api/v1/me/signature', async ({ request }) => {
        const b = (await request.json()) as { body: string; default_on: string };
        saved.push(b);
        return HttpResponse.json({ body: b.body.trim(), default_on: b.body.trim() ? b.default_on : 'email' });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/profile');
    const text = await screen.findByRole('textbox', { name: 'Texto de la firma' });
    expect(screen.getByRole('button', { name: 'Guardar firma' })).toBeDisabled();
    await user.type(text, 'Ana Gómez');
    await user.click(screen.getByRole('button', { name: 'Guardar firma' }));
    expect(await screen.findByText('Firma guardada.')).toBeInTheDocument();
    expect(saved[0]).toEqual({ body: 'Ana Gómez', default_on: 'email' });

    await user.clear(text);
    await user.click(screen.getByRole('button', { name: 'Guardar firma' }));
    expect(await screen.findByText('Firma quitada.')).toBeInTheDocument();
  });
});
