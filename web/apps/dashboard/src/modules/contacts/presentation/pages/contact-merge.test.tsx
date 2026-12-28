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

const contact = (over: Record<string, unknown> = {}) => ({
  id: 'c1',
  name: 'Ana López',
  email: 'ana@example.com',
  phone: null,
  blocked: false,
  deleted: false,
  erased: false,
  version: 3,
  identities: [],
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
  ...over,
});
const OTHER = contact({
  id: 'c2',
  name: 'Ana L.',
  email: null,
  phone: '+34600111222',
  version: 1,
  identities: [
    {
      id: 'i1',
      connection_id: 'k1',
      provider: 'whatsapp',
      connection_label: 'Ventas',
      external_id: '34600111222',
      created_at: '2026-12-01T10:00:00Z',
    },
  ],
});
const PREVIEW = {
  kept: { contact: contact(), conversations: 2, notes: 0 },
  other: { contact: OTHER, conversations: 1, notes: 1 },
  suggested_kept_id: 'c1',
  picks: { name: 'kept', email: 'kept', phone: 'other' },
  conflict_inboxes: [],
};
const empty = { items: [], next_cursor: null };

function as(role: 'admin' | 'supervisor' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/contacts/:id/notes', () => HttpResponse.json(empty)),
    http.get('*/api/v1/contacts/:id/history', () => HttpResponse.json(empty)),
    http.get('*/api/v1/contacts/:id/merges', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/contacts/:id/duplicates', () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('merging contacts (spec 0037)', () => {
  it('finds the other contact, shows the picks and merges with the chosen values', async () => {
    let sent: unknown;
    server.use(
      ...as('supervisor'),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
      http.get('*/api/v1/contacts', () => HttpResponse.json({ items: [contact(), OTHER], next_cursor: null })),
      http.get('*/api/v1/contacts/c1/merge-preview', ({ request }) => {
        expect(new URL(request.url).searchParams.get('other')).toBe('c2');
        return HttpResponse.json(PREVIEW);
      }),
      http.post('*/api/v1/contacts/c1/merge', async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(contact({ version: 4, name: 'Ana L.' }));
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    await user.click(await screen.findByRole('button', { name: 'Unir con otro contacto' }));
    const panel = await screen.findByRole('dialog');
    await user.type(within(panel).getByLabelText('Buscar el otro contacto'), 'an');
    const rows = await within(panel).findAllByRole('button', { name: 'Elegir' });
    expect(rows).toHaveLength(1); // the contact itself is not offered
    await user.click(rows[0] as HTMLElement);

    expect(await within(panel).findByText('Conversaciones: 1')).toBeInTheDocument();
    expect(within(panel).getByText('Canales: whatsapp')).toBeInTheDocument();
    expect(within(panel).getByText('Notas: 1')).toBeInTheDocument();
    // The proposal: the kept value, the other's phone because the kept one is empty.
    expect(within(panel).getByRole('radio', { name: 'Valor de Teléfono: +34600111222' })).toBeChecked();
    await user.click(within(panel).getByRole('radio', { name: 'Valor de Nombre: Ana L.' }));
    await user.click(within(panel).getByRole('button', { name: 'Unir contactos' }));
    await waitFor(() =>
      expect(sent).toEqual({
        other_id: 'c2',
        kept_version: 3,
        other_version: 1,
        picks: { name: 'other', email: 'kept', phone: 'other' },
      }),
    );
  });

  it('blocks the merge while both have an open conversation in the same inbox', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
      http.get('*/api/v1/contacts', () => HttpResponse.json({ items: [OTHER], next_cursor: null })),
      http.get('*/api/v1/contacts/c1/merge-preview', () =>
        HttpResponse.json({ ...PREVIEW, conflict_inboxes: [{ id: 'b1', name: 'Ventas' }] }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    await user.click(await screen.findByRole('button', { name: 'Unir con otro contacto' }));
    const panel = await screen.findByRole('dialog');
    await user.type(within(panel).getByLabelText('Buscar el otro contacto'), 'an');
    await user.click(await within(panel).findByRole('button', { name: 'Elegir' }));
    expect(await within(panel).findByRole('alert')).toHaveTextContent('Ventas');
    expect(within(panel).getByRole('button', { name: 'Unir contactos' })).toBeDisabled();
  });

  it('agents do not see the merge', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
    );
    renderApp('/contacts/c1');
    await screen.findByRole('heading', { name: 'Ana López' });
    expect(screen.queryByRole('button', { name: 'Unir con otro contacto' })).not.toBeInTheDocument();
  });

  it('a merged contact leads to the one that stayed, which says so', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/contacts/c2', () =>
        HttpResponse.json({
          ...OTHER,
          deleted: true,
          phone: null,
          merged_into_id: 'c1',
          merged_at: '2026-12-10T10:00:00Z',
        }),
      ),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
    );
    renderApp('/contacts/c2');
    expect(await screen.findByRole('heading', { name: 'Ana López' })).toBeInTheDocument();
    expect(screen.getByText(/Ana L\. se unió con este contacto el/)).toBeInTheDocument();
  });

  it('the history offers undo while the merge can be undone', async () => {
    let undone = false;
    // The specific handlers go first: the first one that matches answers.
    server.use(
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
      http.get('*/api/v1/contacts/c1/history', () =>
        HttpResponse.json({
          items: [
            {
              id: 'e1',
              kind: 'merged',
              fields: ['phone'],
              actor: { user_id: ME.id, display_name: 'Ana' },
              created_at: '2026-12-10T10:00:00Z',
              other_contact: { id: 'c2', name: 'Ana L.' },
              merge_id: 'm1',
            },
          ],
          next_cursor: null,
        }),
      ),
      http.get('*/api/v1/contacts/c1/merges', () =>
        HttpResponse.json({
          items: [
            {
              id: 'm1',
              merged_id: 'c2',
              merged_name: 'Ana L.',
              actor: { user_id: ME.id, display_name: 'Ana' },
              created_at: '2026-12-10T10:00:00Z',
              undo_until: '2026-12-17T10:00:00Z',
            },
          ],
        }),
      ),
      http.post('*/api/v1/contacts/c1/merges/m1/undo', () => {
        undone = true;
        return HttpResponse.json({ kept: contact(), restored: OTHER, cleared_fields: ['phone'] });
      }),
      ...as('admin'),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    expect(await screen.findByText(/Se unió con Ana L\./)).toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: 'Deshacer' }));
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Deshacer' }));
    await waitFor(() => expect(undone).toBe(true));
    expect(await screen.findByText(/Unión deshecha/)).toBeInTheDocument();
    expect(screen.getByText(/Volvieron vacíos.*Teléfono/)).toBeInTheDocument();
  });
});

const PAIR = {
  id: 'd1',
  contacts: [
    { id: 'c1', name: 'Ana López', email: 'ana@example.com', phone: null },
    { id: 'c2', name: 'Ana L.', email: null, phone: '+5491122334455' },
  ],
  reason: 'phone',
  value: '+5491122334455',
  source: 'widget',
  created_at: '2026-12-01T10:00:00Z',
};

describe('possible duplicates (spec 0065)', () => {
  it('lists the pairs, dismisses one and turns on the automatic merge', async () => {
    let dismissed = false;
    let saved: unknown;
    server.use(
      ...as('admin'),
      http.get('*/api/v1/contacts/duplicates', () =>
        HttpResponse.json(
          dismissed ? { items: [], total: 0, next_cursor: null } : { items: [PAIR], total: 1, next_cursor: null },
        ),
      ),
      http.post('*/api/v1/contacts/duplicates/d1/dismiss', () => {
        dismissed = true;
        return new HttpResponse(null, { status: 204 });
      }),
      http.get('*/api/v1/contacts/settings', () => HttpResponse.json({ auto_merge: false, version: 0 })),
      http.put('*/api/v1/contacts/settings', async ({ request }) => {
        saved = await request.json();
        return HttpResponse.json({ auto_merge: true, version: 1 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts/duplicates');
    expect(await screen.findByText('1 par por revisar')).toBeInTheDocument();
    expect(screen.getByText('Mismo teléfono: +5491122334455')).toBeInTheDocument();
    expect(screen.getByText(/Lo dio en el chat web/)).toBeInTheDocument();

    await user.click(screen.getByRole('checkbox', { name: 'Unir solos los contactos con datos probados' }));
    await waitFor(() => expect(saved).toEqual({ auto_merge: true, version: 0 }));
    await waitFor(() =>
      expect(screen.getByRole('checkbox', { name: 'Unir solos los contactos con datos probados' })).toBeChecked(),
    );

    await user.click(screen.getByRole('button', { name: 'No son la misma persona' }));
    expect(await screen.findByText('Nada por revisar')).toBeInTheDocument();
  });

  it('warns on the contact page and opens the merge with the other contact', async () => {
    server.use(
      // Before the empty default of as().
      http.get('*/api/v1/contacts/c1/duplicates', () => HttpResponse.json({ items: [PAIR] })),
      ...as('supervisor'),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
      http.get('*/api/v1/contacts/c1/merge-preview', ({ request }) => {
        expect(new URL(request.url).searchParams.get('other')).toBe('c2');
        return HttpResponse.json(PREVIEW);
      }),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    expect(
      await screen.findByText('Puede ser la misma persona que Ana L.: tienen el mismo teléfono (+5491122334455).'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Revisar y unir' }));
    const panel = await screen.findByRole('dialog');
    expect(await within(panel).findByText('Conversaciones: 1')).toBeInTheDocument();
  });

  it('agents do not see the list', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/contacts/settings', () => HttpResponse.json({ auto_merge: false, version: 0 })),
    );
    renderApp('/contacts/duplicates');
    expect(await screen.findByText('Necesitas el permiso de unir contactos para ver esta lista.')).toBeInTheDocument();
    expect(await screen.findByRole('checkbox', { name: 'Unir solos los contactos con datos probados' })).toBeDisabled();
  });
});

const conv = (id: string, number: number, status: string) => ({
  id,
  number,
  inbox_id: 'i1',
  contact_id: 'c1',
  status,
  assignee_id: null,
  last_seq: 1,
  unread: false,
  version: 1,
  last_activity_at: '2026-12-10T10:00:00Z',
  created_at: '2026-12-10T09:00:00Z',
});

describe('conversations by channel (spec 0065)', () => {
  it('shows Todas and a tab per channel, and filters by one', async () => {
    const asked: (string | null)[] = [];
    server.use(
      http.get('*/api/v1/conversations/channels', () =>
        HttpResponse.json({
          items: [
            { channel: 'whatsapp', count: 2 },
            { channel: 'email', count: 1 },
          ],
        }),
      ),
      http.get('*/api/v1/conversations', ({ request }) => {
        const channel = new URL(request.url).searchParams.get('channel');
        asked.push(channel);
        const items =
          channel === 'email' ? [conv('k3', 3, 'resolved')] : [conv('k1', 1, 'open'), conv('k2', 2, 'resolved')];
        return HttpResponse.json({ items, next_cursor: null });
      }),
      ...as('agent'),
      http.get('*/api/v1/contacts/c1', () => HttpResponse.json(contact())),
    );
    const user = userEvent.setup();
    renderApp('/contacts/c1');
    const tabs = await screen.findByRole('tablist', { name: 'Canales de las conversaciones' });
    expect(within(tabs).getByRole('tab', { name: 'Todas (3)' })).toHaveAttribute('aria-selected', 'true');
    expect(await screen.findByText('#1')).toBeInTheDocument();
    await user.click(within(tabs).getByRole('tab', { name: /Correo \(1\)/ }));
    expect(await screen.findByText('#3')).toBeInTheDocument();
    expect(screen.queryByText('#1')).not.toBeInTheDocument();
    expect(asked).toContain('email');
  });
});
