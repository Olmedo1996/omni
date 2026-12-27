import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0061: a comment of a post shows where it was written, and is answered in public, by its
// one private message, or hidden, from its own box under it.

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
const until = new Date(Date.now() + 5 * 24 * 3600 * 1000).toISOString();
const comment = {
  id: 'm1',
  conversation_id: 'k1',
  seq: 1,
  direction: 'incoming',
  kind: 'message',
  body: '¿Cuánto sale?',
  sender_type: 'contact',
  sender_id: 'p1',
  delivery_status: 'none',
  content_type: 'comment',
  created_at: '2026-12-10T10:00:00Z',
  comment: { post_ref: '1_2', post_url: 'https://www.facebook.com/1_2', hidden: false, private_reply_until: until },
};
const used = {
  ...comment,
  id: 'm2',
  seq: 2,
  body: '¿Y en rojo?',
  comment: { ...comment.comment, private_reply_id: 'm9' },
};
const answer = {
  ...comment,
  id: 'm3',
  seq: 3,
  direction: 'outgoing',
  body: 'Te escribimos por privado',
  sender_type: 'user',
  sender_id: ME.id,
  delivery_status: 'sent',
  content_type: 'text',
  comment: undefined,
  comment_reply: 'public',
  reply_to: {
    available: true,
    message_id: 'm1',
    sender_type: 'contact',
    direction: 'incoming',
    excerpt: '¿Cuánto sale?',
  },
};

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

interface Call {
  path: string;
  body: Record<string, unknown>;
}

function handlers(calls: Call[], replyStatus = 201) {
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
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv] })),
    http.get('*/api/v1/conversations/k1', () => HttpResponse.json({ ...conv, channel: { templates: false } })),
    http.get('*/api/v1/conversations/k1/messages', () =>
      HttpResponse.json({ items: [answer, used, comment], has_more: false }),
    ),
    http.post('*/api/v1/conversations/k1/messages/:m/:kind', async ({ request, params }) => {
      calls.push({ path: `${params.m}/${params.kind}`, body: (await request.json()) as Record<string, unknown> });
      if (replyStatus !== 201) return HttpResponse.json({ code: 'private_reply_used' }, { status: replyStatus });
      return HttpResponse.json({ ...answer, id: 'm4', seq: 4 }, { status: 201 });
    }),
    http.put('*/api/v1/conversations/k1/messages/:m/hidden', async ({ request, params }) => {
      const body = (await request.json()) as Record<string, unknown>;
      calls.push({ path: `${params.m}/hidden`, body });
      return HttpResponse.json({ ...comment, comment: { ...comment.comment, hidden: body.hidden === true } });
    }),
  ];
}

const rowOf = (el: HTMLElement) => el.closest('.group\\/msg') as HTMLElement;
/** The row of the comment with this text (its answer quotes the same text). */
async function commentRow(log: HTMLElement, text: string): Promise<HTMLElement> {
  await within(log).findAllByText(text);
  const row = within(log)
    .getAllByText(text)
    .map(rowOf)
    .find((r) => within(r).queryByText(/Comentó en una publicación/) !== null);
  if (!row) throw new Error(`no comment row with ${text}`);
  return row;
}

describe('comments of posts (spec 0061)', () => {
  it('shows the comment with its post and answers it in public', async () => {
    const calls: Call[] = [];
    server.use(...handlers(calls));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    const row = await commentRow(log, '¿Cuánto sale?');
    expect(within(row).getByText('Comentó en una publicación')).toBeInTheDocument();
    expect(within(row).getByRole('link', { name: 'Ver publicación' })).toHaveAttribute(
      'href',
      'https://www.facebook.com/1_2',
    );
    expect(within(row).getByText(/Queda 1 respuesta privada/)).toBeInTheDocument();
    expect(within(log).getByText('Respuesta pública')).toBeInTheDocument();

    await user.click(within(row).getByRole('button', { name: 'Responder en público' }));
    await user.type(within(row).getByRole('textbox', { name: 'Respuesta pública' }), 'Sale 100');
    await user.click(within(row).getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]?.path).toBe('m1/public-reply');
    expect(calls[0]?.body).toMatchObject({ body: 'Sale 100' });
    expect(typeof calls[0]?.body.client_message_id).toBe('string');
    expect(await screen.findByText('Respuesta enviada.')).toBeInTheDocument();
  });

  it('offers the private reply only while it can go, says why it failed and hides', async () => {
    const calls: Call[] = [];
    server.use(...handlers(calls, 409));
    const user = userEvent.setup();
    renderApp('/c/k1');
    const log = await screen.findByRole('log', { name: 'Mensajes' });
    const usedRow = await commentRow(log, '¿Y en rojo?');
    expect(within(usedRow).queryByRole('button', { name: 'Responder por privado' })).not.toBeInTheDocument();
    expect(within(usedRow).getByText('Ya tiene su respuesta privada')).toBeInTheDocument();

    const row = await commentRow(log, '¿Cuánto sale?');
    await user.click(within(row).getByRole('button', { name: 'Responder por privado' }));
    const box = within(row).getByRole('textbox', { name: 'Respuesta por privado' });
    await user.type(box, 'Hola');
    await user.click(within(row).getByRole('button', { name: 'Enviar' }));
    expect(await screen.findByText('Este comentario ya tiene su respuesta privada.')).toBeInTheDocument();
    expect(box).toHaveValue('Hola');
    expect(calls[0]?.path).toBe('m1/private-reply');

    await user.click(within(row).getByRole('button', { name: 'Ocultar' }));
    await waitFor(() => expect(calls.some((c) => c.path === 'm1/hidden' && c.body.hidden === true)).toBe(true));
    expect(await screen.findByText('Comentario oculto.')).toBeInTheDocument();
  });
});
