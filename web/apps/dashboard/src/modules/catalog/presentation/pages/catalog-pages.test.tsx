import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0067 §9 in the panel: the catalog in Settings with a new product, the orders of a contact,
// and an order sent with its message and marked paid.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const CONTACT = '0193a6a4-0000-7000-8000-0000000c0001';
const CONV = '0193a6a4-0000-7000-8000-0000000c1001';
const SHIRT = '0193a6a4-0000-7000-8000-0000000a0001';
const ORDER = '0193a6a4-0000-7000-8000-0000000b0001';

const shirt = {
  id: SHIRT,
  name: 'Remera azul',
  sku: 'REM-1',
  description: '',
  price_minor: 1_000_000,
  active: true,
  version: 1,
  created_at: '2027-01-10T10:00:00Z',
  updated_at: '2027-01-10T10:00:00Z',
};

const order = (over: Record<string, unknown> = {}) => ({
  id: ORDER,
  conversation_id: CONV,
  contact_id: CONTACT,
  number: 7,
  status: 'draft',
  currency: 'ARS',
  total_minor: 2_150_000,
  payment: { method: 'link', url: 'https://pago.example.com/l/abc' },
  message_id: null,
  sent_at: null,
  paid_at: null,
  paid_by: null,
  paid_note: null,
  cancelled_at: null,
  created_by: ME.id,
  lines: [
    {
      kind: 'product',
      product_id: SHIRT,
      name: 'Remera azul',
      sku: 'REM-1',
      unit_minor: 1_000_000,
      quantity: 2,
      amount_minor: 2_000_000,
    },
    { kind: 'shipping', name: 'Envío', unit_minor: 150_000, quantity: 1, amount_minor: 150_000 },
  ],
  version: 1,
  created_at: '2027-01-10T10:00:00Z',
  updated_at: '2027-01-10T10:00:00Z',
  ...over,
});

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
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/views', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/custom-attributes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
    http.get('*/api/v1/catalog/settings', () => HttpResponse.json({ currency: 'ARS', version: 1 })),
    http.get('*/api/v1/catalog/products', () => HttpResponse.json({ items: [shirt], next_cursor: null })),
    http.get('*/api/v1/catalog/payment-providers', () =>
      HttpResponse.json({ items: [provider('mercadopago'), provider('stripe')] }),
    ),
  ];
}

const provider = (name: string, over: Record<string, unknown> = {}) => ({
  provider: name,
  connected: false,
  enabled: false,
  hint: null,
  webhook_url: null,
  version: 0,
  updated_at: null,
  ...over,
});

function contactPage() {
  return [
    http.get(`*/api/v1/contacts/${CONTACT}`, () =>
      HttpResponse.json({
        id: CONTACT,
        name: 'Beto Ruiz',
        email: 'beto@example.com',
        phone: null,
        blocked: false,
        deleted: false,
        created_at: '2026-12-01T10:00:00Z',
        erased: false,
        version: 1,
        identities: [],
        updated_at: '2026-12-01T10:00:00Z',
      }),
    ),
    http.get(`*/api/v1/contacts/${CONTACT}/notes`, () => HttpResponse.json({ items: [], next_cursor: null })),
    http.get(`*/api/v1/contacts/${CONTACT}/history`, () => HttpResponse.json({ items: [], next_cursor: null })),
    http.get(`*/api/v1/contacts/${CONTACT}/deals`, () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('Catalog settings (spec 0067 §9)', () => {
  it('lists the products and creates one from its side panel', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.post('*/api/v1/catalog/products', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(
          { ...shirt, id: 'new', name: 'Gorra', sku: null, price_minor: 150_050 },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/catalog');
    const row = await screen.findByTestId('product-row');
    expect(row).toHaveTextContent('Remera azul');
    expect(row).toHaveTextContent('REM-1');
    expect(row).toHaveTextContent(/10\.000/);

    await user.click(screen.getByRole('button', { name: 'Nuevo producto' }));
    const panel = await screen.findByRole('dialog');
    await user.click(within(panel).getByRole('button', { name: 'Crear producto' }));
    expect(within(panel).getByText('Escribe un nombre.')).toBeInTheDocument();
    await user.type(within(panel).getByLabelText('Nombre'), 'Gorra');
    await user.type(within(panel).getByLabelText('Precio'), '1.500,50');
    await user.click(within(panel).getByRole('button', { name: 'Crear producto' }));
    await screen.findByTestId('product-row');
    expect(sent).toEqual({ name: 'Gorra', sku: null, description: '', price_minor: 150_050, active: true });
  });
});

describe('Catalog currency (spec 0067 §9)', () => {
  it('saves the currency and keeps the notice on screen', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.put('*/api/v1/catalog/settings', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ currency: 'USD', version: 2 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/catalog');
    await user.click(await screen.findByRole('combobox', { name: 'Moneda de la empresa' }));
    await user.click(await screen.findByRole('option', { name: 'USD' }));
    await user.click(screen.getByRole('button', { name: 'Guardar moneda' }));
    expect(await screen.findByText('Moneda guardada.')).toBeInTheDocument();
    expect(sent).toEqual({ currency: 'USD', version: 1 });
  });

  it('saves how many hours a payment link lasts, within 1 to 720 (spec 0078)', async () => {
    let sent: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      http.put('*/api/v1/catalog/settings', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ currency: 'ARS', link_hours: 24, version: 2 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/catalog');
    const hours = await screen.findByRole('spinbutton', { name: 'Horas' });
    expect(hours).toHaveValue(72);
    await user.clear(hours);
    await user.type(hours, '900');
    expect(screen.getByText('Elige entre 1 y 720 horas.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Guardar horas' })).toBeDisabled();
    await user.clear(hours);
    await user.type(hours, '24');
    await user.click(screen.getByRole('button', { name: 'Guardar horas' }));
    expect(await screen.findByText(/Horas guardadas/)).toBeInTheDocument();
    expect(sent).toEqual({ currency: 'ARS', version: 1, link_hours: 24 });
  });
});

describe('Orders (spec 0067 §9)', () => {
  it('sends an order with the message the person checked, then marks it paid', async () => {
    let current = order();
    let text: unknown;
    let note: unknown;
    server.use(
      ...base(),
      ...contactPage(),
      http.get(`*/api/v1/contacts/${CONTACT}/orders`, () => HttpResponse.json({ items: [current] })),
      http.get(`*/api/v1/orders/${ORDER}`, () => HttpResponse.json(current)),
      http.post(`*/api/v1/orders/${ORDER}/send`, async ({ request }) => {
        text = ((await request.json()) as Record<string, unknown>).text;
        current = order({ status: 'sent', sent_at: '2027-01-10T11:00:00Z', version: 2 });
        return HttpResponse.json(current);
      }),
      http.post(`*/api/v1/orders/${ORDER}/mark-paid`, async ({ request }) => {
        note = ((await request.json()) as Record<string, unknown>).note;
        current = order({
          status: 'paid',
          sent_at: '2027-01-10T11:00:00Z',
          paid_at: '2027-01-10T12:00:00Z',
          paid_note: 'Comprobante 991',
          version: 3,
        });
        return HttpResponse.json(current);
      }),
    );
    const user = userEvent.setup();
    renderApp(`/contacts/${CONTACT}`);
    const row = await screen.findByTestId('order-row');
    expect(row).toHaveTextContent(/Pedido #7.*21\.500.*Borrador/);

    await user.click(row);
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getAllByTestId('order-line')).toHaveLength(2);
    await user.click(within(sheet).getByRole('button', { name: 'Revisar y enviar' }));
    const preview = await screen.findByLabelText('Mensaje');
    expect((preview as HTMLTextAreaElement).value.split('\n')[0]).toBe('Pedido #7');
    expect((preview as HTMLTextAreaElement).value).toContain('Pagar: https://pago.example.com/l/abc');
    await user.click(screen.getByRole('button', { name: 'Enviar al cliente' }));
    await screen.findByRole('button', { name: 'Marcar pagado' });
    expect(String(text)).toMatch(/^Pedido #7\n2 × Remera azul: .*20\.000/);

    await user.click(screen.getByRole('button', { name: 'Marcar pagado' }));
    await user.type(await screen.findByLabelText('Nota (opcional)'), 'Comprobante 991');
    await user.click(screen.getAllByRole('button', { name: 'Marcar pagado' }).at(-1) as HTMLElement);
    expect(await screen.findByText(/Comprobante 991/)).toBeInTheDocument();
    expect(note).toBe('Comprobante 991');
  });

  it('saves a changed draft before showing its message, and keeps the notices', async () => {
    let current = order();
    let patched: Record<string, unknown> | undefined;
    server.use(
      ...base(),
      ...contactPage(),
      http.get(`*/api/v1/contacts/${CONTACT}/orders`, () => HttpResponse.json({ items: [current] })),
      http.get(`*/api/v1/orders/${ORDER}`, () => HttpResponse.json(current)),
      http.patch(`*/api/v1/orders/${ORDER}`, async ({ request }) => {
        patched = (await request.json()) as Record<string, unknown>;
        current = order({ total_minor: 3_150_000, version: current.version + 1 });
        return HttpResponse.json(current);
      }),
    );
    const user = userEvent.setup();
    renderApp(`/contacts/${CONTACT}`);
    await user.click(await screen.findByTestId('order-row'));
    const sheet = await screen.findByRole('dialog');
    await user.click(within(sheet).getByRole('button', { name: 'Uno más de Remera azul' }));
    await user.click(within(sheet).getByRole('button', { name: 'Guardar borrador' }));
    expect(await screen.findByText('Borrador guardado.')).toBeInTheDocument();
    expect(patched?.version).toBe(1);

    await user.click(screen.getByRole('button', { name: 'Uno más de Remera azul' }));
    await user.click(screen.getByRole('button', { name: 'Revisar y enviar' }));
    expect(await screen.findByLabelText('Mensaje')).toBeInTheDocument();
    expect(patched?.version).toBe(2);
  });

  it('shows that there are no orders yet', async () => {
    server.use(
      ...base(),
      ...contactPage(),
      http.get(`*/api/v1/contacts/${CONTACT}/orders`, () => HttpResponse.json({ items: [] })),
    );
    renderApp(`/contacts/${CONTACT}`);
    expect(await screen.findByText('Todavía no hay pedidos')).toBeInTheDocument();
    // A contact page has no conversation to order in.
    expect(screen.queryByRole('button', { name: 'Nuevo pedido' })).not.toBeInTheDocument();
  });
});

describe('Payment providers (spec 0067 part 2)', () => {
  it('connects Mercado Pago and shows what was saved, never the key', async () => {
    let sent: Record<string, unknown> | undefined;
    let connected = false;
    const saved = provider('mercadopago', {
      connected: true,
      enabled: true,
      hint: '…0000',
      webhook_url: 'https://omni.example.com/webhooks/payments/mercadopago/tok',
      version: 1,
    });
    // Before base(): the first handler that matches answers.
    server.use(
      http.get('*/api/v1/catalog/payment-providers', () =>
        HttpResponse.json({ items: [connected ? saved : provider('mercadopago'), provider('stripe')] }),
      ),
      ...base(),
      http.put('*/api/v1/catalog/payment-providers/mercadopago', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        if (sent.secret === 'APP_USR-wrong-token')
          return HttpResponse.json({ code: 'provider_rejected', status: 422 }, { status: 422 });
        connected = true;
        return HttpResponse.json(saved);
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/catalog');
    const form = await screen.findByRole('form', { name: 'Mercado Pago' });
    expect(within(form).getByText('Sin conectar')).toBeInTheDocument();
    await user.type(within(form).getByLabelText('Access token'), 'APP_USR-wrong-token');
    await user.type(within(form).getByLabelText('Clave secreta de webhooks'), 'mp-secret-0000');
    await user.click(within(form).getByRole('button', { name: 'Conectar' }));
    expect(await within(form).findByText(/rechazó las claves/)).toBeInTheDocument();

    await user.clear(within(form).getByLabelText('Access token'));
    await user.type(within(form).getByLabelText('Access token'), 'APP_USR-good-0000');
    await user.click(within(form).getByRole('button', { name: 'Conectar' }));
    expect(await screen.findByText('Conectado (…0000)')).toBeInTheDocument();
    const again = screen.getByRole('form', { name: 'Mercado Pago' });
    expect(within(again).getByLabelText('Dirección de avisos')).toHaveValue(
      'https://omni.example.com/webhooks/payments/mercadopago/tok',
    );
    expect(within(again).getByLabelText('Access token')).toHaveValue('');
    expect(sent).toEqual({
      enabled: true,
      test_mode: false,
      secret: 'APP_USR-good-0000',
      webhook_secret: 'mp-secret-0000',
      version: 0,
    });
    expect(within(again).queryByLabelText('Son claves de prueba')).not.toBeInTheDocument();
  });

  it('connects Bancard with its own key names and test keys (spec 0068)', async () => {
    let sent: Record<string, unknown> | undefined;
    const saved = provider('bancard', { connected: true, enabled: true, test_mode: true, hint: '…0000', version: 1 });
    server.use(
      http.get('*/api/v1/catalog/payment-providers', () =>
        HttpResponse.json({ items: [provider('mercadopago'), sent ? saved : provider('bancard')] }),
      ),
      ...base(),
      http.put('*/api/v1/catalog/payment-providers/bancard', async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(saved);
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/catalog');
    const form = await screen.findByRole('form', { name: 'Bancard' });
    await user.type(within(form).getByLabelText('Clave privada'), 'bancard-private-0000');
    await user.type(within(form).getByLabelText('Clave pública'), 'bancard-public-0000');
    await user.click(within(form).getByLabelText('Son claves de prueba'));
    await user.click(within(form).getByRole('button', { name: 'Conectar' }));
    expect(await screen.findByText('Prueba')).toBeInTheDocument();
    expect(sent).toMatchObject({
      test_mode: true,
      secret: 'bancard-private-0000',
      webhook_secret: 'bancard-public-0000',
    });
  });

  it('sends an order paid through Mercado Pago with the place for its link', async () => {
    let current = order({ payment: { method: 'mercadopago', url: null } });
    let text: unknown;
    server.use(
      http.get('*/api/v1/catalog/settings', () =>
        HttpResponse.json({ currency: 'ARS', version: 1, payment_providers: ['mercadopago'] }),
      ),
      ...base(),
      ...contactPage(),
      http.get(`*/api/v1/contacts/${CONTACT}/orders`, () => HttpResponse.json({ items: [current] })),
      http.get(`*/api/v1/orders/${ORDER}`, () => HttpResponse.json(current)),
      http.post(`*/api/v1/orders/${ORDER}/send`, async ({ request }) => {
        text = ((await request.json()) as Record<string, unknown>).text;
        current = order({
          status: 'sent',
          sent_at: '2027-01-10T11:00:00Z',
          payment: { method: 'mercadopago', url: 'https://mp.example.com/pay/1' },
          version: 2,
        });
        return HttpResponse.json(current);
      }),
    );
    const user = userEvent.setup();
    renderApp(`/contacts/${CONTACT}`);
    await user.click(await screen.findByTestId('order-row'));
    const sheet = await screen.findByRole('dialog');
    expect(within(sheet).getByText(/Omni crea el link de Mercado Pago/)).toBeInTheDocument();
    await user.click(within(sheet).getByRole('button', { name: 'Revisar y enviar' }));
    const preview = (await screen.findByLabelText('Mensaje')) as HTMLTextAreaElement;
    expect(preview.value).toContain('Pagar: {{link}}');
    expect(screen.getByText(/Omni crea el link de pago y lo pone donde dice \{\{link\}\}/)).toBeInTheDocument();

    // Without its place the link would have nowhere to go.
    await user.clear(preview);
    await user.type(preview, 'Pedido #7');
    expect(screen.getByRole('button', { name: 'Enviar al cliente' })).toBeDisabled();
    await user.type(preview, ' pagá en {{{{link}}');
    await user.click(screen.getByRole('button', { name: 'Enviar al cliente' }));
    await screen.findByRole('button', { name: 'Marcar pagado' });
    expect(text).toBe('Pedido #7 pagá en {{link}}');
  });
});
