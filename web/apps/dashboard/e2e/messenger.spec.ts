import { expect, test } from '@playwright/test';

import { login, turnOffAutoAssign, useDemoCompany } from './helpers';

// Journey of spec 0051 against the real backend and the fake Meta of cmd/fakemetachat
// (make meta-fake). The backend runs with MESSENGER_ENABLED=true and META_GRAPH_BASE_URL at
// the fake. Without the fake the journey is skipped.

const META = process.env.FAKE_META_CHAT_URL || 'http://127.0.0.1:9094';
const PAGE_ID = '100000000000001';
const TOKEN = 'EAAdevfakemessengerpagetoken01';
const APP_SECRET = 'devfakemetachatappsecret01';

test('an admin connects a Facebook page and answers a Messenger contact', async ({ page }) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make meta-fake)');

  const stamp = Date.now();
  const name = `Messenger ${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'Messenger' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('ID de la página de Facebook').fill(PAGE_ID);
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Nombre', { exact: true }).fill(name);
    await page.getByRole('button', { name: 'Siguiente' }).click();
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
  await turnOffAutoAssign(page);
  const inboxUrl = page.url();

  // Connection: the page Meta reported, the webhook URL and its verify token.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText('Tienda de prueba')).toBeVisible();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  const verify = await page.getByRole('textbox', { name: 'Token de verificación' }).inputValue();
  expect(webhook).toContain(`/webhooks/messenger/${verify}`);
  const challenge = await page.request.get(webhook, {
    params: { 'hub.mode': 'subscribe', 'hub.verify_token': verify, 'hub.challenge': '4242' },
  });
  expect(await challenge.text()).toBe('4242');
  expect(
    (await page.request.post(`${META}/_fake/webhook`, { data: { channel: 'messenger', url: webhook } })).ok(),
  ).toBe(true);

  // The contact writes; omni reads the name from Meta.
  const text = `Hola, ¿tienen envíos? ${stamp}`;
  const inbound = await page.request.post(`${META}/_fake/inbound`, {
    data: { channel: 'messenger', from: '7100000001', text },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);

  await page.goto('/');
  await page.getByRole('link').filter({ hasText: text }).first().click();
  const thread = page.getByRole('log');
  await expect(thread.getByText(text)).toBeVisible();
  await page.getByRole('button', { name: 'Tomar y responder' }).click();
  await expect(page.getByText(/^Ventana de 24 h abierta hasta/)).toBeVisible();
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(`Sí, a todo el país ${stamp}`);
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect
    .poll(async () => {
      const sent = (await (await page.request.get(`${META}/_fake/sent`)).json()) as {
        Text: string;
        MessagingType: string;
      }[];
      return sent.some((s) => s.Text === `Sí, a todo el país ${stamp}` && s.MessagingType === 'RESPONSE');
    })
    .toBe(true);

  // Meta echoes omni's reply (it is not shown twice), and what the team writes in the Meta app
  // shows up as sent from there (spec 0051 §5.4).
  const fromApp = `Lo mando hoy ${stamp}`;
  await page.request.post(`${META}/_fake/echo`, { data: { channel: 'messenger', to: '7100000001', text: fromApp } });
  await expect(thread.getByText(fromApp)).toBeVisible();
  await expect(thread.getByText('Desde la app de Meta').first()).toBeVisible();
  await expect(thread.getByText(`Sí, a todo el país ${stamp}`)).toHaveCount(1);

  // Spec 0061: with comments on, a comment of the post comes into the same conversation and is
  // answered in public from its own box.
  await page.goto(inboxUrl);
  await page.getByRole('checkbox', { name: 'Recibir comentarios de las publicaciones' }).check();
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Guardado.')).toBeVisible();
  const said = `¿Cuánto sale? ${stamp}`;
  const commented = await page.request.post(`${META}/_fake/comment`, {
    data: { channel: 'messenger', from: '7100000001', text: said },
  });
  expect(((await commented.json()) as { omni_status: number }).omni_status).toBe(200);
  await page.goto('/');
  await page.getByRole('link').filter({ hasText: said }).first().click();
  await expect(thread.getByText('Comentó en una publicación').first()).toBeVisible();
  await thread.getByRole('button', { name: 'Responder en público' }).last().click();
  await thread.getByRole('textbox', { name: 'Respuesta pública' }).fill(`Sale 100 ${stamp}`);
  await thread.getByRole('button', { name: 'Enviar' }).click();
  await expect
    .poll(async () => {
      const done = (await (await page.request.get(`${META}/_fake/comments`)).json()) as {
        Kind: string;
        Text: string;
      }[];
      return done.some((a) => a.Kind === 'reply' && a.Text === `Sale 100 ${stamp}`);
    })
    .toBe(true);
});
