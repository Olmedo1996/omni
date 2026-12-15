import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0023 against the real backend (with its worker) and the fake Telegram of
// cmd/faketelegram (make telegram-fake). The backend runs with TELEGRAM_ENABLED=true and
// TELEGRAM_API_BASE_URL=http://127.0.0.1:9098. Without the fake the journey is skipped.

const TELEGRAM = process.env.FAKE_TELEGRAM_URL || 'http://127.0.0.1:9098';
const TOKEN = '7000000001:devfaketelegramtokensecret00000000001';

test('an admin checks the health of a Telegram inbox and changes its webhook URL', async ({ page }) => {
  const up = await page.request.get(`${TELEGRAM}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Telegram is not running (make telegram-fake)');
  await page.request.post(`${TELEGRAM}/_fake/token`, { data: { ok: true } });
  await page.request.post(`${TELEGRAM}/_fake/webhook`, { data: { errors: false } });

  const stamp = Date.now();
  const name = `Salud ${stamp}`;
  const from = 100_000_000 + (stamp % 900_000_000);

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // The fake bot may still be in an inbox of an earlier run: archive that one and try again.
  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'Telegram' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Token del bot').fill(TOKEN);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Nombre', { exact: true }).fill(name);
    await page.getByRole('button', { name: 'Siguiente' }).click();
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

  // Check now asks the channel and the panel shows the answer.
  await page.getByRole('tab', { name: 'Salud' }).click();
  await expect(page.getByRole('heading', { name: 'Salud de la conexión' })).toBeVisible();
  await page.getByRole('button', { name: 'Comprobar ahora' }).click();
  await expect(page.getByText('La conexión con el canal funciona.')).toBeVisible({ timeout: 20_000 });
  await expect(page.getByText('Apunta a Omni')).toBeVisible();

  // The silence alert takes whole hours from 0 to 168.
  await page.getByLabel('Horas sin mensajes').fill('200');
  await page.getByRole('button', { name: 'Guardar', exact: true }).click();
  await expect(page.getByText('Escribe un número entero de 0 a 168.')).toBeVisible();
  await page.getByLabel('Horas sin mensajes').fill('12');
  await page.getByRole('button', { name: 'Guardar', exact: true }).click();
  await expect(page.getByText('Guardado.')).toBeVisible();

  // A new webhook URL: Omni registers it with Telegram, and messages keep arriving.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await page.getByRole('button', { name: 'Cambiar URL' }).click();
  await page.getByRole('button', { name: 'Sí, cambiar' }).click();
  await expect(page.getByText(/URL cambiada\. La anterior funciona hasta el/)).toBeVisible();
  const inbound = await page.request.post(`${TELEGRAM}/_fake/inbound`, {
    data: { from, name: `Beto ${stamp}`, text: 'Hola después del cambio' },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);

  // The list shows the state of each inbox next to its name.
  await page.goto('/settings/inboxes');
  await expect(page.getByRole('row').filter({ hasText: name }).getByText('Funciona')).toBeVisible();

  // Leave the fake bot free for the next run.
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});
