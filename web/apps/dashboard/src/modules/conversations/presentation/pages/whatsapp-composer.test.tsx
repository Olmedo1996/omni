import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0020: the composer of a WhatsApp conversation follows the 24-hour reply window and sends
// approved templates when it is closed.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';

const conv = (over: Record<string, unknown> = {}) => ({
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
  channel: { templates: true, max_text_length: 4096 },
  ...over,
});
const message = (over: Record<string, unknown> = {}) => ({
  id: 'm1',
  conversation_id: 'k1',
  seq: 1,
  direction: 'incoming',
  kind: 'message',
  body: 'Hola, necesito ayuda',
  sender_type: 'contact',
  sender_id: null,
  delivery_status: 'none',
  content_type: 'text',
  created_at: '2026-12-10T10:00:00Z',
  ...over,
});
const contact = {
  id: 'p1',
  name: 'Beto Ruiz',
  email: null,
  phone: '+5491100000000',
  blocked: false,
  deleted: false,
  erased: false,
  version: 1,
  identities: [],
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
};
const ORDER_READY = {
  name: 'order_ready',
  language: 'es',
  category: 'UTILITY',
  body: 'Hola {{1}}, tu pedido {{2}} está listo.',
  variables: ['1', '2'],
};
const closed = { state: 'closed', closes_at: '2026-12-11T10:00:00Z' };
const open = (hours = 5) => ({ state: 'open', closes_at: new Date(Date.now() + hours * 3_600_000).toISOString() });

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

function base(c: Record<string, unknown>, messages = [message()]) {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/contacts/p1', () => HttpResponse.json(contact)),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv()] })),
    http.get('*/api/v1/conversations/k1', () => HttpResponse.json(c)),
    http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: messages, has_more: false })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('WhatsApp composer (spec 0020)', () => {
  it('shows how long the window stays open and limits the text to what WhatsApp accepts', async () => {
    server.use(...base(conv({ reply_window: open() })));
    renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    expect(box).toHaveAttribute('maxLength', '4096');
    expect(screen.getByText(/^Ventana de 24 h abierta hasta/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Plantilla' })).toBeInTheDocument();
  });

  it('closes the reply when the window is closed but keeps internal notes', async () => {
    server.use(...base(conv({ reply_window: closed })));
    const user = userEvent.setup();
    renderApp('/c/k1');
    expect(await screen.findByText('Ventana de 24 h cerrada')).toBeInTheDocument();
    expect(screen.getByText(/WhatsApp solo permite enviarle una plantilla aprobada/)).toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Escribe tu respuesta' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Nota' }));
    expect(screen.getByRole('textbox', { name: 'Escribe tu respuesta' })).toBeInTheDocument();
  });

  it('says a channel without templates can only take notes once the window closes', async () => {
    server.use(...base(conv({ reply_window: closed, channel: { templates: false } })));
    renderApp('/c/k1');
    expect(await screen.findByText(/este canal no admite plantillas/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Elegir plantilla' })).not.toBeInTheDocument();
  });

  it('picks a template, previews it with the values and sends it once', async () => {
    const sent: Record<string, unknown>[] = [];
    let listed = 0;
    server.use(
      ...base(conv({ reply_window: closed })),
      http.get('*/api/v1/inboxes/i1/templates', () => {
        listed++;
        return HttpResponse.json({ items: [ORDER_READY, { ...ORDER_READY, name: 'welcome', variables: [] }] });
      }),
      http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
        sent.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json(
          message({
            id: 'm2',
            seq: 2,
            direction: 'outgoing',
            sender_type: 'user',
            sender_id: ME.id,
            delivery_status: 'pending',
            body: 'Hola Beto, tu pedido 42 está listo.',
            content_type: 'template',
            template_name: 'order_ready',
            template_language: 'es',
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    expect(listed).toBe(0);
    await user.click(await screen.findByRole('button', { name: 'Elegir plantilla' }));
    const dialog = await screen.findByRole('dialog', { name: 'Enviar una plantilla' });
    await user.type(within(dialog).getByRole('textbox', { name: 'Buscar plantilla…' }), 'order');
    expect(within(dialog).queryByRole('button', { name: /welcome/ })).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: /order_ready/ }));

    const form = await screen.findByRole('dialog', { name: 'order_ready' });
    const send = within(form).getByRole('button', { name: 'Enviar plantilla' });
    expect(send).toBeDisabled();
    await user.type(within(form).getByLabelText('Valor de {{1}}'), 'Beto');
    await user.type(within(form).getByLabelText('Valor de {{2}}'), ' 42 ');
    expect(within(form).getByTestId('template-preview')).toHaveTextContent('Hola Beto, tu pedido 42 está listo.');
    await user.click(send);
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({
      kind: 'template',
      template: { name: 'order_ready', language: 'es', variables: { '1': 'Beto', '2': '42' } },
      last_seen_seq: 1,
    });
    expect(typeof sent[0]?.client_message_id).toBe('string');
  });

  it('keeps the dialog open with the reason when the template is no longer approved', async () => {
    server.use(
      ...base(conv({ reply_window: closed })),
      http.get('*/api/v1/inboxes/i1/templates', () => HttpResponse.json({ items: [ORDER_READY] })),
      http.post('*/api/v1/conversations/k1/messages', () => problem(422, 'template_not_found')),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('button', { name: 'Elegir plantilla' }));
    await user.click(await screen.findByRole('button', { name: /order_ready/ }));
    const form = await screen.findByRole('dialog', { name: 'order_ready' });
    await user.type(within(form).getByLabelText('Valor de {{1}}'), 'Beto');
    await user.type(within(form).getByLabelText('Valor de {{2}}'), '42');
    await user.click(within(form).getByRole('button', { name: 'Enviar plantilla' }));
    expect(await within(form).findByText('Esa plantilla ya no está aprobada. Elige otra.')).toBeInTheDocument();
  });

  it('explains a number without approved templates', async () => {
    server.use(
      ...base(conv({ reply_window: closed })),
      http.get('*/api/v1/inboxes/i1/templates', () => HttpResponse.json({ items: [] })),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.click(await screen.findByRole('button', { name: 'Elegir plantilla' }));
    expect(await screen.findByText(/no tiene plantillas aprobadas/)).toBeInTheDocument();
  });

  it('says the window closed when a reply arrives too late', async () => {
    server.use(
      ...base(conv({ reply_window: open() })),
      http.post('*/api/v1/conversations/k1/messages', () => problem(422, 'reply_window_closed')),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await user.type(await screen.findByRole('textbox', { name: 'Escribe tu respuesta' }), 'Ya lo reviso');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    expect(await screen.findByText(/Pasaron más de 24 horas/)).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Escribe tu respuesta' })).toHaveValue('Ya lo reviso');
  });

  it('labels media and unsupported messages in the thread', async () => {
    server.use(
      ...base(conv({ reply_window: open() }), [
        message({ id: 'a', seq: 1, content_type: 'image', body: 'la factura' }),
        message({ id: 'b', seq: 2, content_type: 'unsupported', body: '' }),
      ]),
    );
    renderApp('/c/k1');
    expect(await screen.findByText('Imagen')).toBeInTheDocument();
    expect(screen.getByText('la factura')).toBeInTheDocument();
    expect(screen.getByText('Mensaje no compatible')).toBeInTheDocument();
  });

  it('says until when a person can answer with the human agent tag (spec 0051)', async () => {
    const later = new Date(Date.now() + 3 * 24 * 3_600_000).toISOString();
    server.use(...base(conv({ reply_window: { state: 'open', human_agent_closes_at: later } }), []));
    renderApp('/c/k1');
    expect(await screen.findByText(/^Ventana de agente humano hasta/)).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Escribe tu respuesta' })).toBeEnabled();
  });

  it('labels what came from Messenger and Instagram and what the team sent from the Meta app (spec 0051)', async () => {
    server.use(
      ...base(conv({ reply_window: open() }), [
        message({ id: 'a', seq: 1, content_type: 'share', body: 'https://www.instagram.com/p/1' }),
        message({ id: 'b', seq: 2, content_type: 'story_reply', body: 'me encanta' }),
        message({ id: 'c', seq: 3, content_type: 'deleted', body: '' }),
        message({
          id: 'd',
          seq: 4,
          direction: 'outgoing',
          sender_type: 'channel',
          body: 'Te escribo desde el celular',
        }),
      ]),
    );
    renderApp('/c/k1');
    expect(await screen.findByText('Publicación compartida')).toBeInTheDocument();
    expect(screen.getByText('Respondió a tu historia')).toBeInTheDocument();
    expect(screen.getByText('El contacto borró este mensaje')).toBeInTheDocument();
    expect(screen.getByText('Desde la app de Meta')).toBeInTheDocument();
    expect(screen.getByText('Te escribo desde el celular')).toBeInTheDocument();
  });

  it('says why a Telegram message failed when the agent can act on it (spec 0021)', async () => {
    const out = { direction: 'outgoing', sender_type: 'user', sender_id: ME.id, delivery_status: 'failed' };
    server.use(
      ...base(conv({ channel: { templates: false, max_text_length: 4096 } }), [
        message({ id: 'a', seq: 1, body: 'Hola', ...out, failure_code: 'blocked' }),
        message({ id: 'b', seq: 2, body: 'Seguís?', ...out, failure_code: 'chat_not_found' }),
        message({ id: 'c', seq: 3, body: 'Último', ...out, failure_code: 'rejected' }),
      ]),
    );
    renderApp('/c/k1');
    expect(
      await screen.findByText('No se pudo entregar: el cliente bloqueó el bot o borró su cuenta de Telegram'),
    ).toBeInTheDocument();
    expect(screen.getByText('No se pudo entregar: Telegram no encuentra este chat')).toBeInTheDocument();
    expect(screen.getByText('No se pudo entregar')).toBeInTheDocument();
  });

  it('says why a file did not reach Instagram (spec 0074)', async () => {
    const out = { direction: 'outgoing', sender_type: 'user', sender_id: ME.id, delivery_status: 'failed' };
    server.use(
      ...base(conv({ channel: { templates: false, max_text_length: 1000 } }), [
        message({ id: 'a', seq: 1, body: 'Catálogo', ...out, failure_code: '100_2018047' }),
        message({ id: 'b', seq: 2, body: 'Precios', ...out, failure_code: 'files_not_shared' }),
      ]),
    );
    renderApp('/c/k1');
    expect(
      await screen.findByText('No se pudo entregar: Instagram no pudo descargar el archivo; vuelve a enviarlo'),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        'No se pudo entregar: omni no tiene una dirección pública para compartir el archivo con Instagram',
      ),
    ).toBeInTheDocument();
  });
});
