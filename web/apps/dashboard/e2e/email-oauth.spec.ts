import { expect, type Page, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0044 against the real backend and the fake Google of cmd/fakeemail (make
// email-fake), with EMAIL_OAUTH_DEV_URL pointing at it. Without the fake the journey is skipped.

const MAIL = process.env.FAKE_EMAIL_URL || 'http://127.0.0.1:9096';
const ADDRESS = 'soporte@empresa.test';
const READ = { timeout: 45_000 };

async function archiveOpenInbox(page: Page) {
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
}

test('an admin connects a mailbox with Google and reads its mail without a password', async ({ page }) => {
  const up = await page.request.get(`${MAIL}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake mail server is not running (make email-fake)');
  // The first read of a new mailbox waits for the next poll (15 s in the E2E run).
  test.setTimeout(120_000);

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const connect = async () => {
    await page.goto('/settings/inboxes/new?channel=email');
    await page.getByRole('button', { name: 'Conectar con Google' }).click();
    await expect(page.getByRole('heading', { name: 'Google falso' })).toBeVisible();
    await page.getByRole('link', { name: 'Permitir' }).click();
  };
  await connect();
  const done = page.getByText('Buzón conectado. Omni empieza a leerlo en menos de un minuto.');
  const taken = page.getByText('Esa dirección ya tiene una bandeja. Ábrela y usa Volver a conectar.');
  await expect(done.or(taken)).toBeVisible();
  if (await taken.isVisible()) {
    // An earlier run left the fake mailbox in an inbox: archive it and connect again.
    await archiveOpenInbox(page);
    await connect();
    await expect(done).toBeVisible();
  }
  await expect(page.getByRole('heading', { name: ADDRESS })).toBeVisible();

  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText('Conectada con Google')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Volver a conectar con Google' })).toBeVisible();
  await expect(page.getByText('Actualizar credenciales')).toHaveCount(0);

  // A customer writes: omni reads it with the token.
  const stamp = Date.now();
  const subject = `OAuth ${stamp}`;
  const inbound = await page.request.post(`${MAIL}/_fake/inbound`, {
    data: { from: `oauth${stamp}@cliente.test`, subject, text: `Hola por OAuth ${stamp}` },
  });
  expect(inbound.ok()).toBeTruthy();
  await page.goto('/');
  const row = page
    .getByRole('link')
    .filter({ hasText: `oauth${stamp}` })
    .first();
  await expect(async () => {
    await page.reload();
    await expect(row).toBeVisible({ timeout: 2_000 });
  }).toPass(READ);
  await row.click();
  await expect(page.getByRole('log').getByText(`Hola por OAuth ${stamp}`)).toBeVisible();

  // Leave the address free for the password journey (spec 0035).
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${ADDRESS}` }).click();
  await archiveOpenInbox(page);
});
