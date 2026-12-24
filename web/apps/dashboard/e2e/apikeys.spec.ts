import { createHmac } from 'node:crypto';
import { createServer } from 'node:http';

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

// Journey of spec 0043 (part 2): an admin creates a webhook to a receiver served here (the
// backend runs with WEBHOOK_ALLOW_PRIVATE_NETWORK=true), tests it and sees the delivery; the
// receiver checks the signature with the secret shown once.
const RECEIVER_PORT = 4597;

test('an admin creates a webhook, tests it and the receiver verifies the signature', async ({ page }) => {
  const got: { signature: string; body: string; event: string }[] = [];
  const server = createServer((req, res) => {
    let body = '';
    req.on('data', (c) => {
      body += c;
    });
    req.on('end', () => {
      got.push({
        signature: String(req.headers['x-omni-signature'] ?? ''),
        body,
        event: String(req.headers['x-omni-event'] ?? ''),
      });
      res.writeHead(204);
      res.end();
    });
  });
  await new Promise<void>((resolve) => server.listen(RECEIVER_PORT, '127.0.0.1', () => resolve()));
  try {
    const name = `Hook ${Date.now().toString(36)}`;
    await login(page);
    await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
    await useDemoCompany(page);

    await page.goto('/settings/integrations?tab=webhooks');
    await page.getByRole('button', { name: 'Nuevo webhook' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel(/^Nombre/).fill(name);
    await dialog.getByLabel(/^Dirección/).fill(`http://127.0.0.1:${RECEIVER_PORT}/omni`);
    await dialog.getByLabel('Contacto nuevo').check();
    await dialog.getByRole('button', { name: 'Crear webhook' }).click();
    await expect(dialog.getByText('Copia el secreto de firma')).toBeVisible();
    const secret = await dialog.getByLabel('Secreto de firma').inputValue();
    expect(secret).toMatch(/^whsec_/);
    await dialog.getByRole('button', { name: 'Listo, lo guardé' }).click();

    const row = page.getByRole('row', { name: new RegExp(name) });
    await expect(row.getByText('Activo')).toBeVisible();
    await row.getByRole('button', { name: `Abrir ${name}` }).click();
    const detail = page.getByRole('dialog');
    await detail.getByRole('button', { name: 'Probar' }).click();
    await expect(detail.getByText('Prueba enviada: Entregada, Código 204.')).toBeVisible();
    await expect(detail.getByText('Prueba', { exact: true })).toBeVisible();

    expect(got).toHaveLength(1);
    expect(got[0]?.event).toBe('webhook.test');
    const [t, v1] = (got[0]?.signature ?? '').split(',');
    const ts = (t ?? '').replace('t=', '');
    const want = createHmac('sha256', secret).update(`${ts}.${got[0]?.body}`).digest('hex');
    expect(v1).toBe(`v1=${want}`);
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});
