import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0020 against the real backend and the fake Meta of cmd/fakemeta
// (make whatsapp-fake). The backend runs with WHATSAPP_ENABLED=true and
// WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099. Without the fake the journey is skipped.

const META = process.env.FAKE_META_URL || 'http://127.0.0.1:9099';
const TOKEN = 'EAAdevfakemetaaccesstoken0001';
const NEW_TOKEN = `EAAe2enewtoken${Date.now()}`;
const APP_SECRET = 'devfakemetaappsecret0001';

test('an admin connects WhatsApp, answers a contact, sends a template and replaces a rejected token', async ({
  page,
}) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp ${stamp}`;
  const contact = `Beto ${stamp}`;
  const from = `549115${String(stamp).slice(-7)}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // Create the inbox with the values the fake prints. The fake number may still be in an inbox
  // of an earlier run: archive that one and try again.
  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Nombre', { exact: true }).fill(name);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    // Only members of the inbox can take its conversations.
    await page.getByRole('checkbox', { name: /dev@omni\.local/ }).check();
    await page.getByRole('button', { name: 'Crear bandeja' }).click();
  };
  await create();
  const taken = page.getByRole('link', { name: 'Ver la bandeja que la tiene' });
  await expect(page.getByRole('heading', { name }).or(taken)).toBeVisible();
  if (await taken.isVisible()) {
    await taken.click();
    await page.getByRole('button', { name: 'Archivar bandeja' }).click();
    await page.getByRole('button', { name: 'Sí, archivar' }).click();
    await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
    await create();
    await expect(page.getByRole('heading', { name })).toBeVisible();
  }

  // Connection: the number Meta reported, the webhook URL and its verify token.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText('+1 555 010 0001')).toBeVisible();
  await expect(page.getByText('Omni Dev')).toBeVisible();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  const verify = await page.getByRole('textbox', { name: 'Token de verificación' }).inputValue();
  expect(webhook).toContain(`/webhooks/whatsapp/${verify}`);

  // Meta's handshake, then the contact writes.
  const challenge = await page.request.get(webhook, {
    params: { 'hub.mode': 'subscribe', 'hub.verify_token': verify, 'hub.challenge': '4242' },
  });
  expect(await challenge.text()).toBe('4242');
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);
  const inbound = await page.request.post(`${META}/_fake/inbound`, {
    data: { from, name: contact, text: 'Hola, ¿tienen stock?' },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);

  // The agent answers inside the 24-hour window.
  await page.goto('/');
  await page.getByRole('link').filter({ hasText: contact }).first().click();
  const thread = page.getByRole('log');
  await expect(thread.getByText('Hola, ¿tienen stock?')).toBeVisible();
  await page.getByRole('button', { name: 'Tomar y responder' }).click();
  await expect(page.getByText(/^Ventana de 24 h abierta hasta/)).toBeVisible();
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(`Sí, ¿qué modelo? ${stamp}`);
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect
    .poll(async () => {
      const sent = (await (await page.request.get(`${META}/_fake/sent`)).json()) as { Text: string }[];
      return sent.some((s) => s.Text === `Sí, ¿qué modelo? ${stamp}`);
    })
    .toBe(true);

  // An approved template, with its variables and preview.
  await page.getByRole('button', { name: 'Plantilla', exact: true }).click();
  await page.getByRole('button', { name: /order_ready/ }).click();
  await page.getByLabel('Valor de {{1}}').fill('Beto');
  await page.getByLabel('Valor de {{2}}').fill(`A-${stamp}`);
  await expect(page.getByTestId('template-preview')).toHaveText(`Hola Beto, tu pedido A-${stamp} está listo.`);
  await page.getByRole('button', { name: 'Enviar plantilla' }).click();
  await expect(thread.getByText(`Hola Beto, tu pedido A-${stamp} está listo.`)).toBeVisible();
  await expect(thread.getByText('Plantilla order_ready')).toBeVisible();

  // Meta stops accepting the token: the next message fails and the inbox says so.
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: false } });
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill('¿Seguís ahí?');
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect(thread.getByText('No se pudo entregar')).toBeVisible({ timeout: 15_000 });
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText(/El canal rechazó el token al enviar/)).toBeVisible();

  // A new token of the same account fixes it; the webhook URL stays.
  await page.request.post(`${META}/_fake/token`, { data: { token: NEW_TOKEN, ok: true } });
  const form = page.getByRole('form', { name: 'Actualizar credenciales' });
  await form.getByLabel('Token de acceso').fill(NEW_TOKEN);
  await form.getByLabel('Clave secreta de la app').fill(APP_SECRET);
  await form.getByRole('button', { name: 'Guardar credenciales' }).click();
  await expect(page.getByText(/Credenciales actualizadas/)).toBeVisible();
  await expect(page.getByText(/El canal rechazó el token al enviar/)).toHaveCount(0);
  await expect(page.getByRole('textbox', { name: 'URL del webhook' })).toHaveValue(webhook);
  await expect(page.getByText(NEW_TOKEN)).toHaveCount(0);

  // Leave the fake number free for the next run.
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});
