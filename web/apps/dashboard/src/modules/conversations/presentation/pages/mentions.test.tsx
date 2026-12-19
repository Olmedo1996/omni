import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0030 P2: `@` in a note lists who can see the conversation; the note carries their ids
// and shows the names highlighted.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana Gómez',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const BRUNO = '0193a6a4-0000-7000-8000-000000000002';
const CARLA = '0193a6a4-0000-7000-8000-000000000003';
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
const person = (id: string, name: string, role: string) => ({
  user_id: id,
  display_name: name,
  email: `${name.split(' ')[0]?.toLowerCase()}@example.com`,
  role,
  joined_at: '2026-12-01T10:00:00Z',
});
const note = {
  id: 'm1',
  conversation_id: 'k1',
  seq: 1,
  direction: 'outgoing',
  kind: 'note',
  body: 'Mira esto @Bruno Díaz',
  sender_type: 'user',
  sender_id: ME.id,
  delivery_status: 'sent',
  created_at: '2026-12-10T10:00:00Z',
  mention_ids: [BRUNO],
};

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('mentions in notes (spec 0030)', () => {
  it('lists who sees the inbox, inserts the name and sends the id', async () => {
    const sent: Record<string, unknown>[] = [];
    server.use(
      realtimeHandler,
      getGetMeMockHandler(ME),
      http.get('*/api/v1/me/tenants', () =>
        HttpResponse.json({
          items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
          active_tenant_id: ACME,
        }),
      ),
      http.get('*/api/v1/contacts/p1', () => HttpResponse.json({}, { status: 404 })),
      http.get('*/api/v1/inboxes/i1', () => HttpResponse.json({}, { status: 404 })),
      http.get('*/api/v1/inboxes/i1/members', () =>
        HttpResponse.json({ items: [person(ME.id, ME.display_name, 'agent'), person(BRUNO, 'Bruno Díaz', 'agent')] }),
      ),
      http.get('*/api/v1/tenant/members', () =>
        HttpResponse.json({
          items: [
            person(ME.id, ME.display_name, 'agent'),
            person(BRUNO, 'Bruno Díaz', 'agent'),
            person(CARLA, 'Carla Admin', 'admin'),
          ],
        }),
      ),
      http.get('*/api/v1/conversations/counts', () =>
        HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
      ),
      http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/replies', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/macros', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv] })),
      http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv)),
      http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [note], has_more: false })),
      http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
        sent.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    // The note in the thread shows the mention highlighted.
    const mark = await screen.findByText('@Bruno Díaz');
    expect(mark.tagName).toBe('MARK');

    await user.click(await screen.findByRole('button', { name: 'Nota' }));
    const box = screen.getByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, 'Revisen @');
    const list = await screen.findByRole('listbox', { name: 'Personas para mencionar' });
    // Members and admins, never oneself.
    expect(
      within(list)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Bruno Díaz', 'Carla Admin']);
    await user.type(box, 'ca');
    await user.keyboard('{Enter}');
    expect(box).toHaveValue('Revisen @Carla Admin ');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]).toMatchObject({ kind: 'note', body: 'Revisen @Carla Admin', mention_ids: [CARLA] });
  });
});
