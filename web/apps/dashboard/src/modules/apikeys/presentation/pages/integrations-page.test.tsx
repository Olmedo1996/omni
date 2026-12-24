import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';

import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0043 §9 in the panel: an admin creates a key, sees the secret once and revokes a key.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const KEY = {
  id: '0193a6a4-0000-7000-8000-0000000a0001',
  name: 'CRM',
  hint: 'Xy12',
  read_only: false,
  expires_at: null,
  created_by: ME.id,
  created_by_name: 'Bruno Díaz',
  created_at: new Date().toISOString(),
  last_used_at: null,
  revoked_at: null,
  state: 'active',
};

function base() {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'admin', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/tenant', () =>
      HttpResponse.json({
        id: ACME,
        name: 'Acme',
        default_locale: 'es',
        time_zone: 'UTC',
        version: 1,
        my_role: 'admin',
      }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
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

describe('Integrations settings (spec 0043 §9)', () => {
  it('creates a read-only key, shows the secret once and lists it', async () => {
    let keys: Record<string, unknown>[] = [];
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.get('*/api/v1/api-keys', () => HttpResponse.json({ items: keys })),
      http.post('*/api/v1/api-keys', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        const key = { ...KEY, name: sent.name, read_only: sent.read_only, hint: 'AbCd' };
        keys = [key];
        return HttpResponse.json({ key, secret: 'omni_secretvalueAbCd' }, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/integrations');

    expect(await screen.findByText('Aún no hay claves')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Nueva clave' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Crear clave' }));
    expect(await within(dialog).findByText('Escribe un nombre.')).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/^Nombre/), 'Tienda');
    await user.click(within(dialog).getByRole('checkbox'));
    await user.click(within(dialog).getByRole('button', { name: 'Crear clave' }));

    expect(await within(dialog).findByText('Copia la clave ahora')).toBeInTheDocument();
    expect(within(dialog).getByLabelText('Clave de API')).toHaveValue('omni_secretvalueAbCd');
    expect(sent).toEqual({ name: 'Tienda', read_only: true, expires_in_days: 90 });
    await user.click(within(dialog).getByRole('button', { name: 'Listo, la guardé' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const row = (await screen.findByText('Tienda')).closest('tr');
    expect(row).not.toBeNull();
    expect(within(row as HTMLElement).getByText('Solo lectura')).toBeInTheDocument();
    expect(within(row as HTMLElement).getByText('omni_…AbCd')).toBeInTheDocument();
    expect(screen.queryByText('omni_secretvalueAbCd')).not.toBeInTheDocument();
  });

  it('shows a taken name next to the field and revokes a key after confirming', async () => {
    let keys: Record<string, unknown>[] = [KEY];
    let revoked = '';
    server.use(
      ...base(),
      http.get('*/api/v1/api-keys', () => HttpResponse.json({ items: keys })),
      http.post('*/api/v1/api-keys', () =>
        HttpResponse.json({ code: 'name_taken', message: 'taken' }, { status: 409 }),
      ),
      http.delete('*/api/v1/api-keys/:id', ({ params }) => {
        revoked = String(params.id);
        keys = [{ ...KEY, state: 'revoked', revoked_at: new Date().toISOString() }];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/integrations');

    expect(await screen.findByText('CRM')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Nueva clave' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText(/^Nombre/), 'CRM');
    await user.click(within(dialog).getByRole('button', { name: 'Crear clave' }));
    expect(await within(dialog).findByText('Ya hay una clave activa con ese nombre.')).toBeInTheDocument();
    await user.click(within(dialog).getAllByRole('button', { name: 'Cancelar' })[0] as HTMLElement);
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: 'Revocar CRM' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Revocar' }));
    expect(await screen.findByText('Clave revocada.')).toBeInTheDocument();
    expect(revoked).toBe(KEY.id);
    expect(await screen.findByText('Revocada')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Revocar CRM' })).not.toBeInTheDocument();
  });
});
