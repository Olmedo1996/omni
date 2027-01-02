import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0040 in the panel: an admin connects a provider whose key never comes back, adds a priced
// model, picks it per feature with a budget, and sees what the month cost.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const PROVIDER = {
  id: '0193a6a4-0000-7000-8000-0000000a1001',
  kind: 'openai',
  name: 'OpenAI',
  base_url: '',
  has_key: true,
  key_last4: 'wxyz',
  last_error: 'invalid_key',
  last_error_at: new Date().toISOString(),
  version: 1,
  created_at: new Date().toISOString(),
  updated_at: new Date().toISOString(),
};
const MODEL = {
  id: '0193a6a4-0000-7000-8000-0000000a2001',
  provider_id: PROVIDER.id,
  model: 'gpt-4.1-mini',
  purpose: 'chat',
  input_price_per_mtok: 0.4,
  output_price_per_mtok: 1.6,
  features: [],
  version: 1,
};
const SUMMARY = {
  enabled: true,
  month: '2026-12',
  spent_usd: 4.5,
  monthly_budget_usd: null,
  budget_reached: false,
  features: { rewrite: false, summary: false, reply: false, classify: false, embedding: false },
  daily_cap: 200,
  used_today: 0,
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
    http.get('*/api/v1/ai/usage/summary', () => HttpResponse.json(SUMMARY)),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe('AI settings (spec 0040 §9)', () => {
  it('lists providers with their last error and adds one without showing the key', async () => {
    const created: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [PROVIDER] })),
      http.post('*/api/v1/ai/providers', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        created.push(body);
        return HttpResponse.json(
          { ...PROVIDER, id: 'x', name: body.name, kind: body.kind, last_error: null },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    const row = (await screen.findByText('OpenAI', { selector: 'span.font-medium' })).closest('tr') as HTMLElement;
    expect(within(row).getByText('…wxyz')).toBeInTheDocument();
    expect(within(row).getByText(/Error: la clave del proveedor no es válida/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Agregar proveedor' }));
    const dialog = await screen.findByRole('dialog', { name: 'Agregar proveedor' });
    await user.click(within(dialog).getByRole('combobox', { name: 'Proveedor' }));
    await user.click(await screen.findByRole('option', { name: 'DeepSeek' }));
    await user.type(within(dialog).getByLabelText('Nombre'), 'DeepSeek');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    expect(created).toHaveLength(0);
    expect(within(dialog).getByLabelText('Clave de API')).toHaveAttribute('type', 'password');
    await user.type(within(dialog).getByLabelText('Clave de API'), 'sk-secret-1234');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(created).toHaveLength(1));
    expect(created[0]).toMatchObject({ kind: 'deepseek', name: 'DeepSeek', api_key: 'sk-secret-1234' });
    expect(await screen.findByText('Proveedor agregado.')).toBeInTheDocument();
  });

  it('adds a model with its prices and picks it for a feature with a budget', async () => {
    const models: Record<string, unknown>[] = [];
    const saved: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [PROVIDER] })),
      http.get('*/api/v1/ai/models', () => HttpResponse.json({ items: [MODEL] })),
      http.post('*/api/v1/ai/models', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        models.push(body);
        return HttpResponse.json({ ...MODEL, ...body, id: 'm2' }, { status: 201 });
      }),
      http.get('*/api/v1/ai/settings', () =>
        HttpResponse.json({
          enabled: true,
          models: {},
          monthly_budget_usd: null,
          daily_calls_per_user: 200,
          version: 0,
        }),
      ),
      http.put('*/api/v1/ai/settings', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        saved.push(body);
        return HttpResponse.json({ ...body, version: 1 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    await user.click(await screen.findByRole('tab', { name: 'Modelos' }));
    const row = (await screen.findByText('gpt-4.1-mini')).closest('tr') as HTMLElement;
    expect(within(row).getByText(/0,4.*entrada.*1,6.*salida/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Agregar modelo' }));
    const dialog = await screen.findByRole('dialog', { name: 'Agregar modelo' });
    await user.type(within(dialog).getByLabelText('Modelo'), 'gpt-4.1');
    await user.type(within(dialog).getByLabelText('Entrada (USD por millón de tokens)'), 'abc');
    expect(within(dialog).getByText('Escribe un número, como 0,40.')).toBeInTheDocument();
    await user.clear(within(dialog).getByLabelText('Entrada (USD por millón de tokens)'));
    await user.type(within(dialog).getByLabelText('Entrada (USD por millón de tokens)'), '2');
    await user.type(within(dialog).getByLabelText('Salida (USD por millón de tokens)'), '8');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(models).toHaveLength(1));
    expect(models[0]).toMatchObject({
      model: 'gpt-4.1',
      purpose: 'chat',
      input_price_per_mtok: 2,
      output_price_per_mtok: 8,
    });

    await user.click(screen.getByRole('tab', { name: 'Funciones y límites' }));
    await user.click(await screen.findByRole('combobox', { name: 'Reescribir borradores' }));
    await user.click(await screen.findByRole('option', { name: 'gpt-4.1-mini · OpenAI' }));
    await user.type(screen.getByLabelText('Presupuesto del mes (USD)', { selector: 'input' }), '20');
    expect(screen.getByText(/diciembre de 2026.*4,50.*20,00/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toMatchObject({
      enabled: true,
      models: { rewrite: MODEL.id, summary: null },
      monthly_budget_usd: 20,
      daily_calls_per_user: 200,
      version: 0,
    });
  });

  it('adds an audio model priced by the minute and turns on automatic transcription (spec 0054)', async () => {
    const AUDIO = { ...MODEL, id: 'm-audio', model: 'whisper-1', purpose: 'audio', price_per_minute: 0.006 };
    const models: Record<string, unknown>[] = [];
    const saved: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [PROVIDER] })),
      http.get('*/api/v1/ai/models', () => HttpResponse.json({ items: [MODEL, AUDIO] })),
      http.post('*/api/v1/ai/models', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        models.push(body);
        return HttpResponse.json({ ...AUDIO, ...body, id: 'm3' }, { status: 201 });
      }),
      http.get('*/api/v1/ai/settings', () =>
        HttpResponse.json({
          enabled: true,
          models: {},
          monthly_budget_usd: null,
          daily_calls_per_user: 200,
          version: 0,
        }),
      ),
      http.put('*/api/v1/ai/settings', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        saved.push(body);
        return HttpResponse.json({ ...body, version: 1 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    await user.click(await screen.findByRole('tab', { name: 'Modelos' }));
    const row = (await screen.findByText('whisper-1')).closest('tr') as HTMLElement;
    expect(within(row).getByText(/0,006.*por minuto/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Agregar modelo' }));
    const dialog = await screen.findByRole('dialog', { name: 'Agregar modelo' });
    await user.type(within(dialog).getByLabelText('Modelo'), 'whisper-large-v3');
    await user.click(within(dialog).getByRole('combobox', { name: 'Uso' }));
    await user.click(await screen.findByRole('option', { name: 'Audio (transcripción)' }));
    expect(within(dialog).queryByLabelText('Entrada (USD por millón de tokens)')).not.toBeInTheDocument();
    await user.type(within(dialog).getByLabelText('Precio (USD por minuto)'), '0,002');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(models).toHaveLength(1));
    expect(models[0]).toMatchObject({ model: 'whisper-large-v3', purpose: 'audio', price_per_minute: 0.002 });

    await user.click(screen.getByRole('tab', { name: 'Funciones y límites' }));
    expect(screen.queryByLabelText('Transcribir solos los audios de los clientes')).not.toBeInTheDocument();
    await user.click(await screen.findByRole('combobox', { name: 'Transcribir audios' }));
    await user.click(await screen.findByRole('option', { name: 'whisper-1 · OpenAI' }));
    await user.click(screen.getByLabelText('Transcribir solos los audios de los clientes'));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toMatchObject({ models: { transcription: 'm-audio' }, auto_transcribe: true });
  });

  it('marks a chat model with vision and picks it to read images (spec 0054)', async () => {
    const EYE = { ...MODEL, id: 'm-eye', model: 'gpt-4o-mini', vision: true };
    const models: Record<string, unknown>[] = [];
    const saved: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [PROVIDER] })),
      http.get('*/api/v1/ai/models', () => HttpResponse.json({ items: [MODEL, EYE] })),
      http.post('*/api/v1/ai/models', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        models.push(body);
        return HttpResponse.json({ ...EYE, ...body, id: 'm4' }, { status: 201 });
      }),
      http.get('*/api/v1/ai/settings', () =>
        HttpResponse.json({
          enabled: true,
          models: {},
          monthly_budget_usd: null,
          daily_calls_per_user: 200,
          version: 0,
        }),
      ),
      http.put('*/api/v1/ai/settings', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        saved.push(body);
        return HttpResponse.json({ ...body, version: 1 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    await user.click(await screen.findByRole('tab', { name: 'Modelos' }));
    const row = (await screen.findByText('gpt-4o-mini')).closest('tr') as HTMLElement;
    expect(within(row).getByText(/Visión/)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Agregar modelo' }));
    const dialog = await screen.findByRole('dialog', { name: 'Agregar modelo' });
    await user.type(within(dialog).getByLabelText('Modelo'), 'gpt-4.1');
    await user.click(within(dialog).getByLabelText('También lee imágenes (visión)'));
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(models).toHaveLength(1));
    expect(models[0]).toMatchObject({ model: 'gpt-4.1', purpose: 'chat', vision: true });

    await user.click(screen.getByRole('tab', { name: 'Funciones y límites' }));
    await user.click(await screen.findByRole('combobox', { name: 'Leer imágenes' }));
    expect(screen.queryByRole('option', { name: 'gpt-4.1-mini · OpenAI' })).not.toBeInTheDocument();
    await user.click(await screen.findByRole('option', { name: 'gpt-4o-mini · OpenAI' }));
    await user.click(screen.getByLabelText('Leer solas las imágenes de los clientes'));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toMatchObject({ models: { vision: 'm-eye' }, auto_read_images: true });
  });

  it('reads the tone with the classification model and raises the priority only when asked (spec 0058)', async () => {
    const saved: Record<string, unknown>[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [PROVIDER] })),
      http.get('*/api/v1/ai/models', () => HttpResponse.json({ items: [MODEL] })),
      http.get('*/api/v1/ai/settings', () =>
        HttpResponse.json({
          enabled: true,
          models: { classify: MODEL.id },
          monthly_budget_usd: null,
          daily_calls_per_user: 200,
          version: 3,
        }),
      ),
      http.put('*/api/v1/ai/settings', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        saved.push(body);
        return HttpResponse.json({ ...body, version: 4 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    await user.click(await screen.findByRole('tab', { name: 'Funciones y límites' }));
    // No model of its own: the classification one reads it, so the switch shows.
    expect(await screen.findByRole('combobox', { name: 'Leer el tono del cliente' })).toHaveTextContent('Sin modelo');
    expect(screen.queryByLabelText(/Subir la prioridad/)).not.toBeInTheDocument();
    await user.click(screen.getByLabelText('Leer solo el tono de los clientes'));
    await user.click(screen.getByLabelText('Subir la prioridad si el cliente está molesto o tiene urgencia'));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toMatchObject({
      models: { classify: MODEL.id, tone: null },
      auto_tone: true,
      tone_raises_priority: true,
      version: 3,
    });
  });

  it('shows the cost of the month by provider and by feature', async () => {
    const asked: string[] = [];
    server.use(
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/ai/usage', ({ request }) => {
        const group = new URL(request.url).searchParams.get('group') ?? '';
        asked.push(group);
        const item =
          group === 'feature'
            ? {
                key: 'rewrite',
                calls: 3,
                failed: 1,
                input_tokens: 900,
                output_tokens: 300,
                cost_usd: 0.0012,
                estimated: 0,
              }
            : {
                key: 'OpenAI',
                calls: 3,
                failed: 1,
                input_tokens: 900,
                output_tokens: 300,
                cost_usd: 0.0012,
                estimated: 1,
              };
        return HttpResponse.json({ month: '2026-12', group, items: [item], total: item });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    await user.click(await screen.findByRole('tab', { name: 'Uso' }));
    expect(await screen.findByTestId('ai-usage-total')).toHaveTextContent(/0,0012/);
    expect(screen.getByText('Incluye 1 con tokens estimados: el proveedor no los informó.')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Función' }));
    expect(await screen.findByText('Reescribir')).toBeInTheDocument();
    expect(asked).toEqual(['provider', 'feature']);
  });

  it('saves the assistant and tries it in the test chat without saving', async () => {
    const saved: Record<string, unknown>[] = [];
    const tests: Record<string, unknown>[] = [];
    server.use(
      // Before base(): the first handler that matches answers.
      http.get('*/api/v1/teams', () => HttpResponse.json({ items: [{ id: 't1', name: 'Ventas' }] })),
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [PROVIDER] })),
      http.get('*/api/v1/ai/models', () => HttpResponse.json({ items: [MODEL] })),
      http.get('*/api/v1/attributes', ({ request }) =>
        new URL(request.url).searchParams.get('model') === 'conversation'
          ? HttpResponse.json({ items: [] })
          : HttpResponse.json({ items: [{ id: 'a1', model: 'contact', key: 'plan', name: 'Plan', type: 'text' }] }),
      ),
      http.get('*/api/v1/ai/assistant', () =>
        HttpResponse.json({
          enabled: false,
          name: 'Asistente',
          guidelines: '',
          guardrails: '',
          handoff_message: 'Te paso con una persona del equipo, que te responde enseguida.',
          model_id: null,
          max_replies: 5,
          configured: false,
          version: 0,
        }),
      ),
      http.put('*/api/v1/ai/assistant', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        saved.push(body);
        return HttpResponse.json({ ...body, configured: true, version: 1 });
      }),
      http.post('*/api/v1/ai/assistant/test', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        tests.push(body);
        return tests.length === 1
          ? HttpResponse.json({
              action: 'reply',
              text: 'Sí, enviamos a todo el país.',
              sources: [{ source_id: 's1', kind: 'faq', title: '¿Hacen envíos?' }],
              actions: [{ kind: 'label', name: 'vip', outcome: 'simulated' }],
              cost_usd: 0.0003,
            })
          : HttpResponse.json({ action: 'handoff', reason: 'asked_human', sources: [], cost_usd: 0.0002 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    await user.click(await screen.findByRole('tab', { name: 'Asistente' }));
    const name = await screen.findByLabelText('Nombre');
    await user.clear(name);
    await user.type(name, 'Lucía');
    await user.click(screen.getByRole('checkbox', { name: 'Asistente activo' }));
    // Spec 0064: what it reads of the contact and what it would remember of the test customer.
    await user.click(await screen.findByRole('checkbox', { name: 'Plan' }));
    await user.type(screen.getByLabelText('Qué no recordar'), 'Datos de salud');
    await user.type(screen.getByLabelText('Lo que recordaría de este cliente'), 'Tiene el plan Pro');
    // Spec 0064: the actions, each with what it may use.
    await user.click(screen.getByRole('checkbox', { name: 'Poner etiquetas' }));
    expect(screen.getByText('Escribe al menos una etiqueta.')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Etiquetas que puede poner'), 'Facturación, vip');
    await user.click(screen.getByRole('checkbox', { name: 'Pasar a un equipo' }));
    await user.click(await screen.findByRole('checkbox', { name: 'Ventas' }));
    await user.type(screen.getByLabelText('Cuándo pasar a Ventas'), 'Si quiere comprar');

    // The test chat uses what is typed, before it is saved.
    await user.type(screen.getByLabelText('Pregunta como cliente'), '¿Hacen envíos?');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    expect(await screen.findByText('Sí, enviamos a todo el país.')).toBeInTheDocument();
    expect(screen.getByText(/Fuentes: ¿Hacen envíos\?/)).toBeInTheDocument();
    expect(screen.getByText('Etiqueta: vip · simulada')).toBeInTheDocument();
    expect(tests[0]).toMatchObject({
      assistant: { name: 'Lucía', enabled: true, max_replies: 5 },
      turns: [{ role: 'customer', text: '¿Hacen envíos?' }],
      memories: ['Tiene el plan Pro'],
    });
    await user.type(screen.getByLabelText('Pregunta como cliente'), 'Quiero una persona');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    expect(await screen.findByText('Pasaría a una persona: el cliente la pidió')).toBeInTheDocument();
    expect(tests[1]?.turns).toHaveLength(3);
    expect(screen.getByRole('button', { name: 'Enviar' })).toBeDisabled();
    expect(saved).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toHaveLength(1));
    expect(saved[0]).toMatchObject({
      enabled: true,
      name: 'Lucía',
      model_id: null,
      max_replies: 5,
      memory_source: 'none',
      memory_avoid: 'Datos de salud',
      contact_attributes: ['plan'],
      actions: {
        labels: { enabled: true, allowed: ['facturación', 'vip'] },
        teams: { enabled: true, allowed: [{ team_id: 't1', when: 'Si quiere comprar' }] },
        handoff_note: { enabled: true },
        resolve: { enabled: false, message: '' },
      },
      version: 0,
    });
    expect(await screen.findByText('Cambios guardados.')).toBeInTheDocument();
  });

  it('creates an external action, shows its secret once and picks a field from a test call (spec 0064 PR3)', async () => {
    const created: Record<string, unknown>[] = [];
    const tests: Record<string, unknown>[] = [];
    const ACTION = {
      id: '0193a6a4-0000-7000-8000-0000000a5001',
      name: 'Estado del pedido',
      description: 'Cuando el cliente pregunta por su pedido',
      method: 'GET',
      url: 'https://api.acme.example/orders/{{pedido}}',
      auth: { kind: 'bearer', has_credential: true },
      headers: [],
      params: [{ name: 'pedido', type: 'text', description: 'Número de pedido', required: true }],
      identity: 'phone',
      body: '',
      fields: [],
      enabled: true,
      version: 1,
      last_called_at: null,
      last_status: '',
    };
    server.use(
      ...base(),
      http.get('*/api/v1/ai/providers', () => HttpResponse.json({ items: [PROVIDER] })),
      http.get('*/api/v1/ai/models', () => HttpResponse.json({ items: [MODEL] })),
      http.get('*/api/v1/ai/actions', () => HttpResponse.json({ items: created.length > 0 ? [ACTION] : [] })),
      http.post('*/api/v1/ai/actions', async ({ request }) => {
        created.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({ action: ACTION, signing_secret: 'omsec_test123' }, { status: 201 });
      }),
      http.post('*/api/v1/ai/actions/:id/test', async ({ request }) => {
        tests.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({
          ok: true,
          status: '200',
          duration_ms: 42,
          result: '{"order":{"status":"enviado"}}',
          body: '{"order":{"status":"enviado","eta":"mañana"}}',
        });
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/ai');
    await user.click(await screen.findByRole('tab', { name: 'Acciones externas' }));
    expect(await screen.findByText('Sin acciones externas')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Nueva acción' }));

    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(screen.getByText('Escribe un nombre de hasta 60 caracteres.')).toBeInTheDocument();
    expect(created).toHaveLength(0);

    await user.type(screen.getByLabelText('Nombre'), 'Estado del pedido');
    await user.type(screen.getByLabelText('Cuándo usarla'), 'Cuando el cliente pregunta por su pedido');
    // userEvent reads { as the start of a key: {{ types one.
    // The address starts with https:// already.
    await user.type(screen.getByLabelText('Dirección (URL)'), 'api.acme.example/orders/{{{{pedido}}');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(screen.getByText('La dirección o el cuerpo usa un dato que no está en la lista.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Agregar dato' }));
    await user.type(screen.getByLabelText('Nombre del dato 1'), 'pedido');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(created).toHaveLength(1));
    expect(created[0]).toMatchObject({
      name: 'Estado del pedido',
      method: 'GET',
      url: 'https://api.acme.example/orders/{{pedido}}',
      params: [{ name: 'pedido', type: 'text', required: true }],
    });
    expect(await screen.findByText('omsec_test123')).toBeInTheDocument();

    await user.type(screen.getByLabelText('Ejemplo de pedido'), 'A-1');
    await user.type(screen.getByLabelText('Teléfono de ejemplo'), '+595981000000');
    await user.click(screen.getByRole('button', { name: 'Probar' }));
    expect(await screen.findByText('Estado: 200 · 42 ms')).toBeInTheDocument();
    expect(tests[0]).toMatchObject({ input: { pedido: 'A-1' }, phone: '+595981000000' });
    await user.click(screen.getByRole('button', { name: 'order.eta' }));
    expect(screen.getByLabelText('Campos que lee la IA')).toHaveValue('order.eta');
  });
});
