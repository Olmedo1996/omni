import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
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

const summary = (over: Record<string, unknown> = {}) => ({
  id: 'c1',
  name: 'Beto Ruiz',
  email: 'beto@example.com',
  phone: '+34600111222',
  blocked: false,
  deleted: false,
  created_at: '2026-12-01T10:00:00Z',
  ...over,
});
const full = (over: Record<string, unknown> = {}) => ({
  ...summary(),
  erased: false,
  version: 1,
  identities: [],
  updated_at: '2026-12-01T10:00:00Z',
  ...over,
});
const NOTE = {
  id: 'n1',
  body: 'Prefiere por la tarde',
  author: { user_id: ME.id, display_name: 'Ana' },
  created_at: '2026-12-02T10:00:00Z',
  edited_at: null,
};

function as(role: 'admin' | 'supervisor' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
  ];
}

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r', ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('/contacts', () => {
  it('lists contacts, loads the next page with its cursor and searches with two characters', async () => {
    const urls: URL[] = [];
    server.use(
      ...as('agent'),
      http.get('*/api/v1/contacts', ({ request }) => {
        const url = new URL(request.url);
        urls.push(url);
        if (url.searchParams.get('cursor') === 'next-1') {
          return HttpResponse.json({ items: [summary({ id: 'c2', name: 'Carla' })], next_cursor: null });
        }
        return HttpResponse.json({ items: [summary({ blocked: true })], next_cursor: 'next-1' });
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts');
    expect(await screen.findByRole('link', { name: 'Abrir Beto Ruiz' })).toBeInTheDocument();
    expect(screen.getByText('Bloqueado')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Eliminados' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Cargar más' }));
    expect(await screen.findByRole('link', { name: 'Abrir Carla' })).toBeInTheDocument();
    expect(urls.at(-1)?.searchParams.get('cursor')).toBe('next-1');

    // One character is not sent; two are.
    await user.type(screen.getByLabelText('Buscar contactos'), 'b');
    await new Promise((r) => setTimeout(r, 450));
    expect(urls.every((u) => !u.searchParams.has('q'))).toBe(true);
    await user.type(screen.getByLabelText('Buscar contactos'), 'e');
    await waitFor(() => expect(urls.at(-1)?.searchParams.get('q')).toBe('be'));
  });

  it('only administrators see the deleted tab and ask for deleted contacts', async () => {
    const seen: (string | null)[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/contacts', ({ request }) => {
        const deleted = new URL(request.url).searchParams.get('deleted');
        seen.push(deleted);
        return HttpResponse.json({ items: deleted ? [summary({ deleted: true })] : [summary()], next_cursor: null });
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts');
    await screen.findByRole('link', { name: 'Abrir Beto Ruiz' });
    await user.click(screen.getByRole('button', { name: 'Eliminados' }));
    expect(await screen.findByText('Eliminado')).toBeInTheDocument();
    expect(seen).toContain('true');
  });

  it('creates a contact and opens it; a duplicate offers the existing contact', async () => {
    let attempts = 0;
    server.use(
      ...as('agent'),
      http.get('*/api/v1/contacts', () => HttpResponse.json({ items: [], next_cursor: null })),
      http.get('*/api/v1/contacts/c9', () => HttpResponse.json(full({ id: 'c9', name: 'Nuevo' }))),
      http.get('*/api/v1/contacts/c9/notes', () => HttpResponse.json({ items: [], next_cursor: null })),
      http.get('*/api/v1/contacts/c9/history', () => HttpResponse.json({ items: [], next_cursor: null })),
      http.post('*/api/v1/contacts', () => {
        attempts += 1;
        if (attempts === 1) return problem(409, 'duplicate_contact', { meta: { contact_id: 'c1' } });
        return HttpResponse.json(full({ id: 'c9', name: 'Nuevo' }), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderApp('/contacts');
    await user.click(await screen.findByRole('button', { name: 'Nuevo contacto' }));
    await user.click(screen.getByRole('button', { name: 'Crear contacto' }));
    expect(await screen.findByText('Escribe al menos un nombre, un email o un teléfono.')).toBeInTheDocument();
    expect(attempts).toBe(0);

    await user.type(screen.getByLabelText('Email'), 'beto@example.com');
    await user.click(screen.getByRole('button', { name: 'Crear contacto' }));
    expect(await screen.findByText('Ya hay otro contacto con ese email o teléfono.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Ver el contacto existente' })).toHaveAttribute('href', '/contacts/c1');

    await user.click(screen.getByRole('button', { name: 'Crear contacto' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/contacts/c9'));
  });
});

describe('/contacts/$contactId', () => {
  const empty = () => [
    http.get('*/api/v1/contacts/c1/notes', () => HttpResponse.json({ items: [NOTE], next_cursor: null })),
    http.get('*/api/v1/contacts/c1/memories', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/contacts/c1/history', () =>
      HttpResponse.json({
        items: [
          {
            id: 'e2',
            kind: 'updated',
            fields: ['phone'],
            actor: { user_id: ME.id, display_name: 'Ana' },
            created_at: '2026-12-03T10:00:00Z',
          },
          { id: 'e1', kind: 'created', actor: null, created_at: '2026-12-01T10:00:00Z' },
        ],
        next_cursor: null,
      }),
    ),
  ];

  it('saves only what changed, with the version, and explains a conflict with a reload', async () => {
    const sent: { body: unknown; ifMatch: string | null }[] = [];
    server.use(
      ...as('agent'),
      ...empty(),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(full())),
      http.patch('*/api/v1/contacts/c1', async ({ request }) => {
        sent.push({ body: await request.json(), ifMatch: request.headers.get('If-Match') });
        return sent.length === 1
          ? problem(409, 'version_conflict')
          : HttpResponse.json(full({ version: 2, name: 'Beto R.' }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    const name = await screen.findByLabelText('Nombre');
    await user.clear(name);
    await user.type(name, 'Beto R.');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText(/Alguien cambió este contacto/)).toBeInTheDocument();
    expect(sent[0]).toEqual({ body: { name: 'Beto R.' }, ifMatch: '"1"' });
    // Retry with the same text: the second answer succeeds.
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Guardado.')).toBeInTheDocument();
  });

  it('shows notes and history, and an agent cannot block or delete', async () => {
    server.use(
      ...as('agent'),
      ...empty(),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(full())),
    );
    renderApp('/contacts/c1');
    expect(await screen.findByText('Prefiere por la tarde')).toBeInTheDocument();
    expect(await screen.findByText(/Datos cambiados: teléfono/)).toBeInTheDocument();
    expect(screen.getByText(/Contacto creado · el sistema/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Editar' })).toBeInTheDocument();
    for (const name of ['Bloquear', 'Eliminar', 'Eliminar datos personales']) {
      expect(screen.queryByRole('button', { name })).not.toBeInTheDocument();
    }
  });

  it('shows what the AI remembers, edits it with its version, adds one and deletes with undo', async () => {
    const memory = (over: Record<string, unknown> = {}) => ({
      id: 'm1',
      text: 'Tiene el plan Pro',
      source: 'ai',
      updated_by: null,
      conversation_id: 'v1',
      version: 1,
      created_at: '2026-12-02T10:00:00Z',
      updated_at: '2026-12-02T10:00:00Z',
      ...over,
    });
    let items = [memory()];
    const sent: { method: string; body?: unknown }[] = [];
    server.use(
      // Before empty(): the first handler that matches answers.
      http.get('*/api/v1/contacts/c1/memories', () => HttpResponse.json({ items })),
      ...as('agent'),
      ...empty(),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(full())),
      http.patch('*/api/v1/contacts/c1/memories/m1', async ({ request }) => {
        const body = (await request.json()) as { text: string };
        sent.push({ method: 'PATCH', body });
        items = [
          memory({
            text: body.text,
            source: 'person',
            version: 2,
            updated_by: { user_id: ME.id, display_name: 'Ana' },
          }),
        ];
        return HttpResponse.json(items[0]);
      }),
      http.post('*/api/v1/contacts/c1/memories', async ({ request }) => {
        const body = (await request.json()) as { text: string };
        sent.push({ method: 'POST', body });
        const m = memory({ id: 'm2', text: body.text, source: 'person', conversation_id: null });
        items = [m, ...items];
        return HttpResponse.json(m, { status: 201 });
      }),
      http.delete('*/api/v1/contacts/c1/memories/m2', () => {
        sent.push({ method: 'DELETE' });
        items = items.filter((m) => m.id !== 'm2');
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    expect(await screen.findByText('Tiene el plan Pro')).toBeInTheDocument();
    expect(screen.getByText('IA')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Editar «Tiene el plan Pro»' }));
    const edit = screen.getByLabelText('Editar recuerdo');
    await user.clear(edit);
    await user.type(edit, 'Tiene el plan Max{Enter}');
    expect(await screen.findByText('Tiene el plan Max')).toBeInTheDocument();
    expect(sent[0]).toEqual({ method: 'PATCH', body: { text: 'Tiene el plan Max', version: 1 } });
    expect(screen.getByText('Equipo')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Agregar' }));
    await user.type(screen.getByLabelText('Nuevo recuerdo'), 'Prefiere WhatsApp{Enter}');
    expect(await screen.findByText('Prefiere WhatsApp')).toBeInTheDocument();
    expect(sent[1]).toEqual({ method: 'POST', body: { text: 'Prefiere WhatsApp' } });

    // Deleting hides it with an undo; undoing sends nothing.
    await user.click(screen.getByRole('button', { name: 'Borrar «Prefiere WhatsApp»' }));
    expect(screen.queryByText('Prefiere WhatsApp')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Deshacer' }));
    expect(screen.getByText('Prefiere WhatsApp')).toBeInTheDocument();
    // Deleting again goes to the server once the undo is gone.
    await user.click(screen.getByRole('button', { name: 'Borrar «Prefiere WhatsApp»' }));
    await waitFor(() => expect(sent.at(-1)).toEqual({ method: 'DELETE' }), { timeout: 8000 });
    expect(sent.filter((x) => x.method === 'DELETE')).toHaveLength(1);
  }, 15000);

  it('a supervisor blocks with a reason; the notice shows who and why', async () => {
    const bodies: unknown[] = [];
    let blocked = false;
    server.use(
      ...as('supervisor'),
      ...empty(),
      http.get('*/api/v1/contacts/c1', () =>
        HttpResponse.json(
          blocked
            ? full({
                blocked: true,
                version: 2,
                blocked_at: '2026-12-04T10:00:00Z',
                blocked_by: { user_id: ME.id, display_name: 'Ana' },
                block_reason: 'spam',
              })
            : full(),
        ),
      ),
      http.post('*/api/v1/contacts/c1/block', async ({ request }) => {
        bodies.push(await request.json());
        blocked = true;
        return HttpResponse.json(
          full({
            blocked: true,
            version: 2,
            blocked_at: '2026-12-04T10:00:00Z',
            blocked_by: { user_id: ME.id, display_name: 'Ana' },
            block_reason: 'spam',
          }),
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    await user.click(await screen.findByRole('button', { name: 'Bloquear' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.type(within(dialog).getByLabelText('Motivo (opcional)'), 'spam');
    await user.click(within(dialog).getByRole('button', { name: 'Bloquear' }));
    expect(await screen.findByText('Motivo: spam')).toBeInTheDocument();
    expect(bodies).toEqual([{ reason: 'spam' }]);
    expect(screen.getByRole('button', { name: 'Desbloquear' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Eliminar' })).not.toBeInTheDocument();
  });

  it('an administrator erases after confirming and goes back to the list', async () => {
    let confirm: unknown;
    server.use(
      ...as('admin'),
      ...empty(),
      http.get('*/api/v1/contacts', () => HttpResponse.json({ items: [], next_cursor: null })),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(full())),
      http.post('*/api/v1/contacts/c1/erase', async ({ request }) => {
        confirm = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderApp('/contacts/c1');
    await user.click(await screen.findByRole('button', { name: 'Eliminar datos personales' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/No se puede deshacer/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Eliminar para siempre' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/contacts'));
    expect(confirm).toEqual({ confirm: true });
  });

  it('a deleted contact is restorable by an admin and takes no new notes', async () => {
    server.use(
      ...as('admin'),
      ...empty(),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(full({ deleted: true }))),
    );
    renderApp('/contacts/c1');
    expect(await screen.findByText(/Este contacto está eliminado/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Restaurar' })).toBeInTheDocument();
    expect(screen.getByText('Restaura el contacto para añadir o editar notas.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Guardar' })).not.toBeInTheDocument();
  });

  it('an erased contact shows only its history', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/contacts/c1', () =>
        HttpResponse.json(full({ erased: true, deleted: true, name: null, email: null, phone: null })),
      ),
      http.get('*/api/v1/contacts/c1/history', () =>
        HttpResponse.json({
          items: [
            {
              id: 'e1',
              kind: 'erased',
              actor: { user_id: ME.id, display_name: 'Ana' },
              created_at: '2026-12-05T10:00:00Z',
            },
          ],
          next_cursor: null,
        }),
      ),
    );
    renderApp('/contacts/c1');
    expect(await screen.findByText(/se eliminaron para siempre/)).toBeInTheDocument();
    expect(await screen.findByText(/Datos personales eliminados · Ana/)).toBeInTheDocument();
    expect(screen.queryByLabelText('Nombre')).not.toBeInTheDocument();
    expect(screen.queryByText('Notas')).not.toBeInTheDocument();
  });

  it('a contact that does not exist says so', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/contacts/c1', () => problem(404, 'not_found')),
    );
    renderApp('/contacts/c1');
    expect(await screen.findByText('El contacto no existe o ya no tienes acceso.')).toBeInTheDocument();
  });
});
