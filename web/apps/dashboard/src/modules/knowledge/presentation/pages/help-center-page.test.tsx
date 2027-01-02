import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';

import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0049 in the panel: an admin sets up the help center, adds categories and orders them;
// an agent only reads the settings.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const CHAT = '0193a6a4-0000-7000-8000-0000000b0001';
const cat = (n: number, name: string, position: number) => ({
  id: `0193a6a4-0000-7000-8000-0000000d000${n}`,
  name,
  slug: name.toLowerCase(),
  description: '',
  position,
  version: 1,
  sources: n,
});

function base(role: 'admin' | 'agent') {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/tenant', () =>
      HttpResponse.json({ id: ACME, name: 'Acme', default_locale: 'es', time_zone: 'UTC', version: 1, my_role: role }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () =>
      HttpResponse.json({
        items: [
          {
            id: CHAT,
            name: 'Chat del sitio',
            reply_policy: 'any_member',
            reopen_window_days: 0,
            sender_name_style: 'agent',
            business_name: null,
            version: 1,
            archived: false,
            member_count: 1,
            my_access: 'admin',
            connection: { provider: 'webchat', config: {} },
            created_at: new Date().toISOString(),
            health_state: 'ok',
            silence_alert_hours: null,
            auto_assign: false,
            auto_assign_max_per_agent: null,
            incoming_file_kinds: ['image'],
          },
        ],
      }),
    ),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('Help center settings (spec 0049 §9)', () => {
  it('saves the settings, adds a category and moves it up', async () => {
    const saved: Record<string, unknown>[] = [];
    const created: Record<string, unknown>[] = [];
    const orders: unknown[] = [];
    let cats = [cat(1, 'Envíos', 0)];
    let center: Record<string, unknown> = {
      stored: false,
      enabled: false,
      slug: 'acme',
      name: 'Acme',
      welcome: '',
      color: '#2563eb',
      website_url: '',
      chat_inbox_id: null,
      noindex: false,
      has_logo: false,
      version: 0,
    };
    server.use(
      ...base('admin'),
      http.get('*/api/v1/help-center', () => HttpResponse.json(center)),
      http.put('*/api/v1/help-center', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        saved.push(body);
        center = { ...center, ...body, stored: true, version: 1 };
        return HttpResponse.json(center);
      }),
      http.get('*/api/v1/knowledge/categories', () => HttpResponse.json({ items: cats })),
      http.post('*/api/v1/knowledge/categories', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        created.push(body);
        const c = cat(2, String(body.name), 1);
        cats = [...cats, c];
        return HttpResponse.json(c, { status: 201 });
      }),
      http.put('*/api/v1/knowledge/categories/order', async ({ request }) => {
        const { ids } = (await request.json()) as { ids: string[] };
        orders.push(ids);
        cats = ids.map((id, i) => ({ ...(cats.find((c) => c.id === id) as ReturnType<typeof cat>), position: i }));
        return HttpResponse.json({ items: cats });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/knowledge/help-center');

    expect(await screen.findByText('Guarda los ajustes para publicar la dirección.')).toBeInTheDocument();
    const slug = screen.getByLabelText('Dirección');
    await user.clear(slug);
    await user.type(slug, 'api');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Esa dirección está reservada. Elige otra.')).toBeInTheDocument();
    expect(saved).toHaveLength(0);

    await user.clear(slug);
    await user.type(slug, 'ayuda-acme');
    await user.click(screen.getByLabelText('Publicar el centro de ayuda'));
    await user.clear(screen.getByLabelText('Texto de bienvenida'));
    await user.type(screen.getByLabelText('Texto de bienvenida'), '¿En qué te ayudamos?');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toMatchObject({ enabled: true, slug: 'ayuda-acme', welcome: '¿En qué te ayudamos?' });
    expect(saved[0]).not.toHaveProperty('chat_inbox_id');
    expect(await screen.findByText('Centro de ayuda guardado.')).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'Abrir' })).toHaveAttribute(
      'href',
      `${window.location.origin}/help/ayuda-acme`,
    );
    expect(screen.getByText('Logo')).toBeInTheDocument();

    const list = screen.getByRole('list', { name: 'Categorías' });
    expect(within(list).getByText('Envíos')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Nombre de la categoría'), 'Pagos');
    await user.click(screen.getByRole('button', { name: 'Agregar categoría' }));
    await waitFor(() => expect(created).toEqual([{ name: 'Pagos', description: '' }]));
    expect(await within(list).findByText('Pagos')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Subir Pagos' }));
    await waitFor(() => expect(orders).toEqual([[cat(2, 'Pagos', 1).id, cat(1, 'Envíos', 0).id]]));
    expect(await screen.findByText('Orden guardado.')).toBeInTheDocument();
  });

  it('shows an agent the settings without the controls', async () => {
    server.use(
      ...base('agent'),
      http.get('*/api/v1/help-center', () =>
        HttpResponse.json({
          stored: true,
          enabled: true,
          slug: 'acme',
          name: 'Acme',
          welcome: '',
          color: '#2563eb',
          website_url: '',
          chat_inbox_id: null,
          noindex: false,
          has_logo: false,
          version: 3,
        }),
      ),
      http.get('*/api/v1/knowledge/categories', () => HttpResponse.json({ items: [cat(1, 'Envíos', 0)] })),
    );
    renderApp('/automation/knowledge/help-center');
    expect(await screen.findByRole('link', { name: 'Abrir' })).toBeInTheDocument();
    expect(screen.getByLabelText('Dirección')).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Guardar' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Agregar categoría' })).not.toBeInTheDocument();
    expect(await screen.findByText('Envíos')).toBeInTheDocument();
  });
});
