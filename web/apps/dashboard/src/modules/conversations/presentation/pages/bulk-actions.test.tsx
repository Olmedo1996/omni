import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0026: selecting conversations, acting on all of them and opening the next one after resolving.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';

const conv = (id: string, number: number, contact: string, over: Record<string, unknown> = {}) => ({
  id,
  number,
  inbox_id: 'i1',
  contact_id: contact,
  status: 'open',
  assignee_id: ME.id,
  last_seq: 1,
  unread: false,
  version: 3,
  last_activity_at: '2026-12-10T10:00:00Z',
  created_at: '2026-12-10T09:00:00Z',
  ...over,
});
const person = (id: string, name: string) => ({
  id,
  name,
  email: null,
  phone: null,
  blocked: false,
  deleted: false,
  erased: false,
  version: 1,
  identities: [],
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
});
const LIST = [conv('k1', 7, 'p1'), conv('k2', 8, 'p2'), conv('k3', 9, 'p3')];
const sending = {
  id: 'mc1',
  scope: 'shared',
  name: 'Cerrar envío',
  actions: [{ type: 'send_message', body: 'Ya salió tu pedido.' }, { type: 'resolve' }],
  version: 2,
  updated_at: '2026-12-10T10:00:00Z',
};

function base(list: unknown[] = LIST) {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'supervisor', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/contacts/:id', ({ params }) =>
      HttpResponse.json(
        person(String(params.id), { p1: 'Beto Ruiz', p2: 'Carla Paz', p3: 'Dino Sosa' }[String(params.id)] ?? 'X'),
      ),
    ),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 3, unassigned: 0, open: 3, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/macros', () => HttpResponse.json({ items: [sending] })),
    http.get('*/api/v1/replies', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes/i1', () => HttpResponse.json({}, { status: 404 })),
    http.get('*/api/v1/inboxes/i1/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: list })),
    http.get('*/api/v1/conversations/:id/messages', () => HttpResponse.json({ items: [], has_more: false })),
    http.get('*/api/v1/conversations/:id', ({ params }) =>
      HttpResponse.json((list as { id: string }[]).find((c) => c.id === params.id) ?? LIST[0]),
    ),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => {
  server.resetHandlers();
  localStorage.removeItem('omni.nextOnResolve');
});
afterAll(() => server.close());

/** The header of the open conversation, found by its contact (the panel repeats the name). */
async function header(name: string): Promise<HTMLElement> {
  await waitFor(() => expect(screen.getAllByRole('heading', { name }).some((h) => h.closest('header'))).toBe(true));
  return screen
    .getAllByRole('heading', { name })
    .find((h) => h.closest('header'))
    ?.closest('header') as HTMLElement;
}

/** Picks an item of a submenu: Radix opens it on hover, which jsdom lacks, so it goes by keyboard. */
// The actions menu shows one list at a time: choose the list, then the item in it.
async function pick(user: ReturnType<typeof userEvent.setup>, list: string, item: string) {
  await user.click(await screen.findByRole('menuitem', { name: list }));
  await user.click(await screen.findByRole('menuitem', { name: item }));
}

const box = (number: number) => screen.findByRole('checkbox', { name: `Seleccionar la conversación n.º ${number}` });

describe('bulk actions (spec 0026)', () => {
  it('resolves the selected ones after confirming, shows each outcome and keeps the failed one selected', async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/bulk', async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({
          operation_id: 'op1',
          duplicate: false,
          summary: { changed: 1, unchanged: 0, failed: 1, not_processed: 0 },
          items: [{ outcome: 'changed' }, { outcome: 'failed', reason: 'not_owner' }],
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    await user.click(await box(7));
    await user.click(await box(8));
    const bar = screen.getByRole('region', { name: 'Conversaciones seleccionadas' });
    expect(within(bar).getByText('2 seleccionadas')).toBeInTheDocument();

    await user.click(within(bar).getByRole('button', { name: 'Resolver' }));
    const dialog = await screen.findByRole('alertdialog', { name: '¿Resolver 2 conversaciones?' });
    await user.click(within(dialog).getByRole('button', { name: 'Aplicar' }));

    expect(await within(bar).findByText('1 cambiada · 1 no se pudo')).toBeInTheDocument();
    expect(bodies).toHaveLength(1);
    expect(bodies[0]).toMatchObject({ conversation_ids: ['k1', 'k2'], action: { type: 'resolve' } });
    expect(typeof bodies[0]?.idempotency_key).toBe('string');

    await user.click(within(bar).getByRole('button', { name: 'Ver cuáles' }));
    const failed = within(bar).getByRole('list', { name: 'Conversaciones que no se cambiaron' });
    expect(failed).toHaveTextContent('#8');
    expect(failed).toHaveTextContent('Carla Paz');
    expect(failed).toHaveTextContent('La tiene otra persona asignada y no eres supervisor');
    expect(await box(8)).toBeChecked();
    expect(await box(7)).not.toBeChecked();
  });

  it('marks a range with Shift, selects the loaded ones and clears with Esc', async () => {
    server.use(...base());
    const user = userEvent.setup();
    renderApp('/');
    await user.click(await box(7));
    await user.keyboard('{Shift>}');
    await user.click(await box(9));
    await user.keyboard('{/Shift}');
    expect(await box(8)).toBeChecked();
    expect(screen.getByText('3 seleccionadas')).toBeInTheDocument();

    await user.click(await box(8));
    expect(screen.getByText('2 seleccionadas')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Seleccionar las cargadas' }));
    expect(screen.getByText('Se seleccionaron las 3 cargadas.')).toBeInTheDocument();

    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Conversaciones seleccionadas' })).toBeNull());
  });

  it('marks the open conversation with x and acts on one without asking', async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/bulk', async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({
          operation_id: 'op1',
          duplicate: false,
          summary: { changed: 0, unchanged: 1, failed: 0, not_processed: 0 },
          items: [{ outcome: 'unchanged' }],
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k2');
    await header('Carla Paz');
    await user.keyboard('x');
    expect(await box(8)).toBeChecked();
    const bar = screen.getByRole('region', { name: 'Conversaciones seleccionadas' });
    await user.click(within(bar).getByRole('button', { name: 'Acciones' }));
    // Volver returns to the first list of the menu.
    await pick(user, 'Equipo', 'Volver');
    await pick(user, 'Prioridad', 'Alta');
    expect(await within(bar).findByText('1 ya estaba así')).toBeInTheDocument();
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(bodies[0]).toMatchObject({ conversation_ids: ['k2'], action: { type: 'set_priority', priority: 'high' } });
  });

  it('asks apart before a macro writes to customers, even for one conversation', async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/bulk', async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({
          operation_id: 'op1',
          duplicate: false,
          summary: { changed: 0, unchanged: 0, failed: 1, not_processed: 0 },
          items: [{ outcome: 'failed', reason: 'macro_not_applicable', detail: 'variable_missing' }],
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    await user.click(await box(7));
    const bar = screen.getByRole('region', { name: 'Conversaciones seleccionadas' });
    await user.click(within(bar).getByRole('button', { name: 'Acciones' }));
    await pick(user, 'Macro', 'Cerrar envío');
    const dialog = await screen.findByRole('alertdialog', { name: '¿Enviar un mensaje a 1 cliente?' });
    expect(dialog).toHaveTextContent('Enviar mensaje');
    await user.click(within(dialog).getByRole('button', { name: 'Sí, enviar' }));
    await user.click(await within(bar).findByRole('button', { name: 'Ver cuáles' }));
    expect(within(bar).getByRole('list')).toHaveTextContent(
      'La macro no se puede aplicar: falta un dato para el mensaje',
    );
    expect(bodies[0]).toMatchObject({ action: { type: 'apply_macro', macro_id: 'mc1', macro_version: 2 } });
  });

  it('retries what was not processed with the same key', async () => {
    const keys: unknown[] = [];
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/bulk', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        keys.push(body.idempotency_key);
        const done = keys.length > 1;
        return HttpResponse.json({
          operation_id: 'op1',
          duplicate: done,
          summary: { changed: 2, unchanged: 0, failed: 0, not_processed: done ? 0 : 1 },
          items: [{ outcome: 'changed' }, { outcome: done ? 'changed' : 'not_processed' }],
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    await user.click(await box(7));
    await user.click(await box(8));
    const bar = screen.getByRole('region', { name: 'Conversaciones seleccionadas' });
    await user.click(within(bar).getByRole('button', { name: 'Resolver' }));
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Aplicar' }));
    await user.click(await within(bar).findByRole('button', { name: 'Reintentar las que faltan' }));
    expect(
      await within(bar).findByText('Esta operación ya se había aplicado; se muestra su resultado.'),
    ).toBeInTheDocument();
    expect(keys).toHaveLength(2);
    expect(keys[1]).toBe(keys[0]);
  });

  it('offers the same actions in the palette, in their own section', async () => {
    let body: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/bulk', async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({
          operation_id: 'op1',
          duplicate: false,
          summary: { changed: 2, unchanged: 0, failed: 0, not_processed: 0 },
          items: [{ outcome: 'changed' }, { outcome: 'changed' }],
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/');
    await user.click(await box(7));
    await user.click(await box(9));
    await user.keyboard('{Control>}k{/Control}');
    const palette = await screen.findByRole('dialog', { name: 'Paleta de comandos' });
    await user.click(within(palette).getByRole('button', { name: /Seleccionadas \(2\): asignármelas/ }));
    const confirm = await screen.findByRole('alertdialog', { name: '¿Asignar 2 conversaciones a Ana?' });
    await user.click(within(confirm).getByRole('button', { name: 'Aplicar' }));
    await waitFor(() =>
      expect(body).toMatchObject({ conversation_ids: ['k1', 'k3'], action: { type: 'assign', user_id: ME.id } }),
    );
  });

  it('explains a request over the limit', async () => {
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/bulk', () =>
        HttpResponse.json(
          {
            type: 'about:blank',
            title: 'x',
            status: 422,
            code: 'too_many_conversations',
            instance: '/x',
            request_id: 'r',
          },
          { status: 422, headers: { 'Content-Type': 'application/problem+json' } },
        ),
      ),
    );
    const user = userEvent.setup();
    renderApp('/');
    await user.click(await box(7));
    await user.click(screen.getByRole('button', { name: 'Resolver' }));
    expect(await screen.findByText('Puedes aplicar una acción a 100 conversaciones como máximo.')).toBeInTheDocument();
  });
});

describe('next conversation (spec 0026 §4)', () => {
  function resolving() {
    return http.post('*/api/v1/conversations/:id/resolve', ({ params }) =>
      HttpResponse.json({ ...(LIST.find((c) => c.id === params.id) ?? LIST[0]), status: 'resolved', version: 4 }),
    );
  }

  it('opens the next one of the list after resolving the open one', async () => {
    server.use(...base(), resolving());
    const user = userEvent.setup();
    const { router } = renderApp('/c/k2');
    const top = await header('Carla Paz');
    await user.click(within(top).getByRole('button', { name: 'Resolver' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/c/k3'));
  });

  it('opens the previous one when the resolved one was the last', async () => {
    server.use(...base(), resolving());
    const user = userEvent.setup();
    const { router } = renderApp('/c/k3');
    const top = await header('Dino Sosa');
    await user.click(within(top).getByRole('button', { name: 'Resolver' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/c/k2'));
  });

  it('stays on the resolved one when the option is off', async () => {
    localStorage.setItem('omni.nextOnResolve', 'off');
    let resolved = false;
    server.use(
      ...base(),
      http.post('*/api/v1/conversations/:id/resolve', () => {
        resolved = true;
        return HttpResponse.json({ ...LIST[1], status: 'resolved', version: 4 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderApp('/c/k2');
    const top = await header('Carla Paz');
    await user.click(within(top).getByRole('button', { name: 'Resolver' }));
    await waitFor(() => expect(resolved).toBe(true));
    expect(router.state.location.pathname).toBe('/c/k2');
  });
});
