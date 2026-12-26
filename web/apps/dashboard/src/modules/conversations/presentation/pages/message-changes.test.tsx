import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0055 part 2: the author edits a sent message in place and deletes one after confirming;
// «editado» opens the earlier texts, and a deleted message says who took it back.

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
const person = (id: string, name: string, role: string) => ({
  user_id: id,
  display_name: name,
  email: `${name.split(' ')[0]?.toLowerCase()}@example.com`,
  role,
  joined_at: '2026-12-01T10:00:00Z',
});
const mine = {
  id: 'm1',
  conversation_id: 'k1',
  seq: 1,
  direction: 'outgoing',
  kind: 'message',
  body: 'Hola, ya lo enviamos',
  format: 'text',
  sender_type: 'user',
  sender_id: ME.id,
  delivery_status: 'delivered',
  edit_version: 1,
  created_at: new Date(Date.now() - 60_000).toISOString(),
};
const edited = {
  ...mine,
  id: 'm2',
  seq: 2,
  body: 'Mañana llega',
  edit_version: 2,
  edited_at: new Date(Date.now() - 30_000).toISOString(),
};
const gone = {
  ...mine,
  id: 'm3',
  seq: 3,
  body: '',
  content_type: 'deleted',
  deleted_at: new Date(Date.now() - 10_000).toISOString(),
  deleted_by: ME.id,
};

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

interface Calls {
  edits: Record<string, unknown>[];
  deletes: string[];
}

function handlers(calls: Calls, editStatus = 200) {
  return [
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
      HttpResponse.json({ items: [person(ME.id, ME.display_name, 'agent')] }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [person(ME.id, ME.display_name, 'agent')] })),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/replies', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/macros', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/attributes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv] })),
    http.get('*/api/v1/conversations/k1', () =>
      HttpResponse.json({ ...conv, channel: { templates: false, edit: true, delete: true, edit_window_hours: 48 } }),
    ),
    http.get('*/api/v1/conversations/k1/messages', () =>
      HttpResponse.json({ items: [gone, edited, mine], has_more: false }),
    ),
    http.get('*/api/v1/conversations/k1/messages/m2/versions', () =>
      HttpResponse.json({
        items: [
          { id: 'v1', body: 'Mañana llega, creo', format: 'text', retracted: false, created_at: edited.edited_at },
        ],
      }),
    ),
    http.patch('*/api/v1/conversations/k1/messages/m1', async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      calls.edits.push(body);
      if (editStatus !== 200) {
        return HttpResponse.json(
          { code: 'change_rejected', title: 'rejected', status: editStatus },
          { status: editStatus, headers: { 'Content-Type': 'application/problem+json' } },
        );
      }
      return HttpResponse.json({ ...mine, body: body.body, edit_version: 2, edited_at: new Date().toISOString() });
    }),
    http.delete('*/api/v1/conversations/k1/messages/m1', () => {
      calls.deletes.push('m1');
      return new HttpResponse(null, { status: 204 });
    }),
  ];
}

function rowOf(el: HTMLElement): HTMLElement {
  return el.closest('.group\\/msg') as HTMLElement;
}

describe('editing and deleting messages (spec 0055)', () => {
  it('edits a sent message in place with the version it read', async () => {
    const calls: Calls = { edits: [], deletes: [] };
    server.use(...handlers(calls));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    const row = rowOf(await within(log).findByText('Hola, ya lo enviamos'));
    await user.click(within(row).getByRole('button', { name: 'Editar' }));
    const box = within(row).getByRole('textbox', { name: 'Nuevo texto del mensaje' });
    expect(box).toHaveFocus();
    await user.clear(box);
    await user.type(box, 'Hola, sale hoy');
    await user.click(within(row).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(calls.edits).toHaveLength(1));
    expect(calls.edits[0]).toEqual({ body: 'Hola, sale hoy', format: 'text', edit_version: 1 });
    expect(await within(log).findByText('Hola, sale hoy')).toBeInTheDocument();
  });

  it('keeps the editor open when the channel refuses, and Escape leaves the text as it was', async () => {
    const calls: Calls = { edits: [], deletes: [] };
    server.use(...handlers(calls, 422));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    const row = rowOf(await within(log).findByText('Hola, ya lo enviamos'));
    await user.click(within(row).getByRole('button', { name: 'Editar' }));
    const box = within(row).getByRole('textbox', { name: 'Nuevo texto del mensaje' });
    await user.type(box, '!');
    await user.click(within(row).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(calls.edits).toHaveLength(1));
    expect(await screen.findByText('El canal no aceptó el cambio; el mensaje quedó como estaba.')).toBeInTheDocument();
    // The focus goes back to the text to fix, so Escape reaches the editor.
    await waitFor(() => expect(within(row).getByRole('textbox', { name: 'Nuevo texto del mensaje' })).toHaveFocus());
    await user.keyboard('{Escape}');
    expect(within(row).queryByRole('textbox', { name: 'Nuevo texto del mensaje' })).not.toBeInTheDocument();
    expect(within(row).getByText('Hola, ya lo enviamos')).toBeInTheDocument();
  });

  it('deletes after confirming, warning that the customer stops seeing it', async () => {
    const calls: Calls = { edits: [], deletes: [] };
    server.use(...handlers(calls));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    const row = rowOf(await within(log).findByText('Hola, ya lo enviamos'));
    await user.click(within(row).getByRole('button', { name: 'Borrar' }));
    const dialog = await screen.findByRole('alertdialog', { name: '¿Borrar este mensaje?' });
    expect(within(dialog).getByText(/El cliente también deja de verlo/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Borrar' }));
    await waitFor(() => expect(calls.deletes).toEqual(['m1']));
  });

  it('shows «editado» with the earlier texts, and who deleted a message', async () => {
    server.use(...handlers({ edits: [], deletes: [] }));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    expect(await within(log).findByText('Borraste este mensaje')).toBeInTheDocument();
    const row = rowOf(within(log).getByText('Mañana llega'));
    await user.click(within(row).getByRole('button', { name: 'editado' }));
    expect(await within(row).findByText('Mañana llega, creo')).toBeInTheDocument();
  });
});
