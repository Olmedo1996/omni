import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0043 (part 1) against the real backend: an admin creates an API key, another
// system uses it with no session cookie, and once revoked the key no longer gets in. The
// request fixture has no cookies, so only the key authenticates it.

test('an admin creates an API key, it reads the inboxes and stops working once revoked', async ({ page, request }) => {
  const name = `E2E ${Date.now().toString(36)}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.goto('/settings/integrations');
  await expect(page.getByRole('heading', { name: 'Integraciones', level: 1 })).toBeVisible();
  await page.getByRole('button', { name: 'Nueva clave' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel(/^Nombre/).fill(name);
  await dialog.getByRole('checkbox').check();
  await dialog.getByRole('button', { name: 'Crear clave' }).click();
  await expect(dialog.getByText('Copia la clave ahora')).toBeVisible();
  const secret = await dialog.getByLabel('Clave de API').inputValue();
  expect(secret).toMatch(/^omni_[A-Za-z0-9_-]{59}$/);
  await dialog.getByRole('button', { name: 'Listo, la guardé' }).click();

  const row = page.getByRole('row', { name: new RegExp(name) });
  await expect(row.getByText('Solo lectura')).toBeVisible();
  await expect(row.getByText(`omni_…${secret.slice(-4)}`)).toBeVisible();

  const auth = { Authorization: `Bearer ${secret}` };
  const inboxes = await request.get('/api/v1/inboxes', { headers: auth });
  expect(inboxes.status()).toBe(200);
  // A read-only key can not write, and no key reaches the company settings.
  const write = await request.post('/api/v1/contacts', { headers: auth, data: { name: 'Desde la API' } });
  expect(write.status()).toBe(403);
  expect(((await write.json()) as { code: string }).code).toBe('read_only_key');
  expect((await request.get('/api/v1/api-keys', { headers: auth })).status()).toBe(403);

  await row.getByRole('button', { name: `Revocar ${name}` }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Revocar' }).click();
  await expect(page.getByText('Clave revocada.')).toBeVisible();
  await expect(row.getByText('Revocada')).toBeVisible();
  const after = await request.get('/api/v1/inboxes', { headers: auth });
  expect(after.status()).toBe(401);
  expect(((await after.json()) as { code: string }).code).toBe('invalid_api_key');
});
