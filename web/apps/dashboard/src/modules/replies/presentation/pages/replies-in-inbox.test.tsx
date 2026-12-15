import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0024 in the inbox: the `/` menu of the composer and the Macros section of the panel.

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
const reply = (shortcut: string, body: string, scope = 'shared') => ({
  id: `${shortcut}-${scope}`,
  scope,
  shortcut,
  title: shortcut[0]?.toUpperCase() + shortcut.slice(1),
  body,
  version: 1,
  updated_at: '2026-12-10T10:00:00Z',
});
const macro = {
  id: 'mc1',
  scope: 'shared',
  name: 'Cerrar envío',
  actions: [
    { type: 'send_message', body: 'Hola {{contact.first_name}}, ya salió tu pedido.' },
    { type: 'add_tags', tags: ['envío'] },
    { type: 'resolve' },
  ],
  version: 2,
  updated_at: '2026-12-10T10:00:00Z',
};

function base() {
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
    http.get('*/api/v1/inboxes/i1', () => HttpResponse.json({ id: 'i1', name: 'Soporte' }, { status: 404 })),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv] })),
    http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv)),
    http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: [], has_more: false })),
    http.get('*/api/v1/replies', () =>
      HttpResponse.json({
        items: [
          reply('envio', 'Tu horario de entrega es mañana.'),
          reply('horario', 'Hola {{contact.first_name}}, abrimos de 9 a 18.'),
          reply('email', 'Te escribimos a {{contact.email}}.'),
        ],
      }),
    ),
    http.get('*/api/v1/macros', () => HttpResponse.json({ items: [macro] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('canned replies in the composer (spec 0024)', () => {
  it('opens with /, ranks by shortcut and inserts with the contact name filled', async () => {
    server.use(...base());
    const user = userEvent.setup();
    renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, '/hor');
    const list = await screen.findByRole('listbox', { name: 'Respuestas predefinidas' });
    const options = within(list).getAllByRole('option');
    expect(options[0]).toHaveTextContent('/horario');
    expect(options[1]).toHaveTextContent('/envio');
    await user.keyboard('{Enter}');
    expect(box).toHaveValue('Hola Beto, abrimos de 9 a 18.');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('marks a variable without a value and asks before sending it', async () => {
    const sent: unknown[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
        sent.push(await request.json());
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, '/email');
    await screen.findByRole('listbox');
    await user.keyboard('{Enter}');
    expect(box).toHaveValue('Te escribimos a {{contact.email}}.');
    expect(screen.getByText(/Falta el valor de Email del contacto/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    expect(await screen.findByText(/todavía tiene variables sin valor: Email del contacto/)).toBeInTheDocument();
    expect(sent).toHaveLength(0);
    await user.click(screen.getByRole('button', { name: 'Enviar igual' }));
    await waitFor(() => expect(sent).toHaveLength(1));
  });

  it('closes with Esc and leaves the / as written', async () => {
    server.use(...base());
    const user = userEvent.setup();
    renderApp('/c/k1');
    const box = await screen.findByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, '/zz');
    expect(await screen.findByText('Sin respuestas que coincidan')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(screen.queryByText('Sin respuestas que coincidan')).not.toBeInTheDocument();
    expect(box).toHaveValue('/zz');
  });
});

describe('macros in the panel (spec 0024)', () => {
  it('previews with the real values and applies once with one key', async () => {
    // The macro resolves: with the default, the inbox would open the next one (spec 0026 §4).
    localStorage.setItem('omni.nextOnResolve', 'off');
    const applied: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/k1/macros/mc1/preview', () =>
        HttpResponse.json({
          macro_id: 'mc1',
          macro_version: 2,
          applicable: true,
          actions: [
            {
              index: 0,
              action: { type: 'send_message', body: 'Hola Beto, ya salió tu pedido.' },
              missing_variables: [],
            },
            { index: 1, action: { type: 'add_tags', tags: ['envío'] }, missing_variables: [] },
            { index: 2, action: { type: 'resolve' }, missing_variables: [] },
          ],
        }),
      ),
      http.post('*/api/v1/conversations/k1/macros/mc1/apply', async ({ request }) => {
        applied.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({
          macro_id: 'mc1',
          conversation_id: 'k1',
          duplicate: false,
          results: [
            { index: 0, action: 'send_message', outcome: 'applied' },
            { index: 1, action: 'add_tags', outcome: 'unchanged' },
            { index: 2, action: 'resolve', outcome: 'applied' },
          ],
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    const panel = await screen.findByRole('region', { name: 'Macros' });
    await user.click(await within(panel).findByRole('button', { name: /Cerrar envío/ }));
    const dialog = await screen.findByRole('dialog', { name: 'Aplicar «Cerrar envío»' });
    expect(await within(dialog).findByText('Enviar: Hola Beto, ya salió tu pedido.')).toBeInTheDocument();
    expect(within(dialog).getByText('Etiquetas: envío')).toBeInTheDocument();
    const apply = within(dialog).getByRole('button', { name: 'Aplicar' });
    await user.dblClick(apply);
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(applied).toHaveLength(1);
    expect(applied[0]).toMatchObject({ macro_version: 2 });
    expect(typeof applied[0]?.idempotency_key).toBe('string');
    expect(within(panel).getByText('Macro aplicada: 3 acciones.')).toBeInTheDocument();
    expect(within(panel).getByText('Etiquetas: envío (ya estaba así)')).toBeInTheDocument();
    localStorage.removeItem('omni.nextOnResolve');
  });

  it('explains why a macro cannot be applied and keeps Apply off', async () => {
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/k1/macros/mc1/preview', () =>
        HttpResponse.json({
          macro_id: 'mc1',
          macro_version: 2,
          applicable: false,
          actions: [
            {
              index: 0,
              action: { type: 'send_message', body: 'Te escribimos a {{contact.email}}' },
              missing_variables: ['contact.email'],
              problem: 'variable_missing',
            },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    const panel = await screen.findByRole('region', { name: 'Macros' });
    await user.click(await within(panel).findByRole('button', { name: /Cerrar envío/ }));
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText(/Falta el valor de contact.email/)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Aplicar' })).toBeDisabled();
  });
});
