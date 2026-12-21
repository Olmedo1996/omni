import { expect, test } from '@playwright/test';

import { login, turnOffAutoAssign, useDemoCompany } from './helpers';

// Journey of spec 0021 against the real backend and the fake Telegram of cmd/faketelegram
// (make telegram-fake). The backend runs with TELEGRAM_ENABLED=true and
// TELEGRAM_API_BASE_URL=http://127.0.0.1:9098. Without the fake the journey is skipped.

const TELEGRAM = process.env.FAKE_TELEGRAM_URL || 'http://127.0.0.1:9098';
const TOKEN = '7000000001:devfaketelegramtokensecret00000000001';

interface Sent {
  chat_id: number;
  text: string;
}

test('an admin connects a Telegram bot, answers a contact and recovers from a revoked token', async ({ page }) => {
  const up = await page.request.get(`${TELEGRAM}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Telegram is not running (make telegram-fake)');
  await page.request.post(`${TELEGRAM}/_fake/token`, { data: { ok: true } });

  const stamp = Date.now();
  const name = `Telegram ${stamp}`;
  const contact = `Beto ${stamp}`;
  const from = 100_000_000 + (stamp % 900_000_000);

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // Only the bot token is asked for. The fake bot may still be in an inbox of an earlier run:
  // archive that one and try again.
  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'Telegram' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Token del bot').fill(TOKEN);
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
  // The conversation is taken by hand below, so nobody may receive it automatically first.
  await turnOffAutoAssign(page);

  // Connection: the bot Telegram reported, and omni registered its webhook by itself.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByRole('link', { name: 'Abrir en Telegram: @omni_dev_bot' })).toHaveAttribute(
    'href',
    'https://t.me/omni_dev_bot',
  );
  await expect(page.getByText(/Los mensajes llegan solos/)).toBeVisible();

  // The contact writes to the bot.
  const inbound = await page.request.post(`${TELEGRAM}/_fake/inbound`, {
    data: { from, name: contact, text: 'Hola, ¿tienen stock?' },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);

  // The agent answers.
  await page.goto('/');
  await page.getByRole('link').filter({ hasText: contact }).first().click();
  const thread = page.getByRole('log');
  await expect(thread.getByText('Hola, ¿tienen stock?')).toBeVisible();
  await page.getByRole('button', { name: 'Tomar y responder' }).click();
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(`Sí, ¿qué modelo? ${stamp}`);
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect
    .poll(async () => {
      const sent = (await (await page.request.get(`${TELEGRAM}/_fake/sent`)).json()) as Sent[];
      return sent.some((s) => s.chat_id === from && s.text === `Sí, ¿qué modelo? ${stamp}`);
    })
    .toBe(true);

  // A long thread scrolls inside its column: it opens at the newest message, the composer stays
  // in view and the page itself does not scroll.
  for (let i = 1; i <= 30; i++) {
    await page.request.post(`${TELEGRAM}/_fake/inbound`, {
      data: { from, name: contact, text: `Mensaje ${i} ${stamp}` },
    });
  }
  await page.reload();
  await expect(thread.getByText(`Mensaje 30 ${stamp}`)).toBeInViewport({ timeout: 15_000 });
  await expect(page.getByRole('textbox', { name: 'Escribe tu respuesta' })).toBeInViewport();
  expect(
    await page.evaluate(() => document.documentElement.scrollHeight <= window.innerHeight + 1),
    'the page itself does not scroll',
  ).toBe(true);
  await thread.evaluate((el) => {
    el.scrollTop = 0;
  });
  await expect(page.getByRole('textbox', { name: 'Escribe tu respuesta' })).toBeInViewport();

  // The token is revoked in BotFather: the next message fails and the inbox says so.
  await page.request.post(`${TELEGRAM}/_fake/token`, { data: { ok: false } });
  // The thread is still scrolled to the top: the message the agent sends comes into view anyway.
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill('¿Seguís ahí?');
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect(thread.getByText('¿Seguís ahí?')).toBeInViewport();
  await expect(thread.getByText('No se pudo entregar')).toBeVisible({ timeout: 15_000 });
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText(/El canal rechazó el token al enviar/)).toBeVisible();

  // Saving a working token fixes it and registers the webhook again.
  await page.request.post(`${TELEGRAM}/_fake/token`, { data: { ok: true } });
  const form = page.getByRole('form', { name: 'Actualizar credenciales' });
  await form.getByLabel('Token del bot').fill(TOKEN);
  await form.getByRole('button', { name: 'Guardar credenciales' }).click();
  await expect(page.getByText(/Credenciales actualizadas/)).toBeVisible();
  await expect(page.getByText(/El canal rechazó el token al enviar/)).toHaveCount(0);
  await expect(page.getByText(/Los mensajes llegan solos/)).toBeVisible();
  await expect(page.getByText(TOKEN)).toHaveCount(0);

  // Leave the fake bot free for the next run.
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});
