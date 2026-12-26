import { createServer, type Server } from 'node:http';

import { expect, type Frame, test } from '@playwright/test';

import { login, turnOffAutoAssign, useDemoCompany } from './helpers';

// Journey of spec 0053 against the real backend: an admin marks a conversation attribute as
// required to resolve in one new web chat inbox; resolving a conversation there asks for it, and
// it resolves with the value in the same step.

const SITE_PORT = 4597;
const SITE = `http://127.0.0.1:${SITE_PORT}`;

function serveSite(installCode: string): Promise<Server> {
  const html = `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>Tienda</title></head><body><h1>Tienda</h1>${installCode}</body></html>`;
  const server = createServer((_req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(html);
  });
  return new Promise((resolve) => server.listen(SITE_PORT, '127.0.0.1', () => resolve(server)));
}

test('resolving asks for the required attribute and resolves with it', async ({ page, browser }) => {
  const stamp = Date.now();
  const inbox = `Cierre ${stamp}`;
  const attribute = `Motivo ${stamp}`;
  const reason = `Resuelto ${stamp}`;
  // Stay on the conversation after resolving to check its value, instead of opening the next
  // one (spec 0026, on by default and stored in the browser).
  await page.addInitScript(() => {
    try {
      localStorage.setItem('omni.nextOnResolve', 'off');
    } catch {
      // about:blank has no storage; the app's own pages do.
    }
  });

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.goto('/settings/inboxes/new');
  await page.getByRole('radio', { name: 'Chat web' }).check();
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Dirección del sitio').fill(SITE);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(inbox);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('checkbox', { name: /dev@omni\.local/ }).check();
  await page.getByRole('button', { name: 'Crear bandeja' }).click();
  await expect(page.getByRole('heading', { name: inbox })).toBeVisible();
  await turnOffAutoAssign(page);
  await page.getByRole('tab', { name: 'Instalación' }).click();
  const installCode = await page.getByRole('textbox', { name: 'Código del widget' }).inputValue();

  // The attribute, required only in the new inbox.
  await page.goto('/settings/attributes');
  await page.getByRole('tab', { name: 'Conversaciones' }).click();
  await page.getByRole('button', { name: 'Nuevo atributo' }).click();
  const panel = page.getByRole('dialog', { name: 'Nuevo atributo' });
  await panel.getByLabel('Nombre visible').fill(attribute);
  await panel.getByRole('checkbox', { name: 'Obligatorio para resolver' }).click();
  await panel.getByRole('checkbox', { name: inbox, exact: true }).click();
  await panel.getByRole('button', { name: 'Crear atributo' }).click();
  await expect(page.getByText('Atributo creado.')).toBeVisible();
  await expect(page.getByRole('row', { name: new RegExp(attribute) })).toContainText('Para resolver');

  const server = await serveSite(installCode);
  const visitorContext = await browser.newContext({ locale: 'es-ES' });
  try {
    const site = await visitorContext.newPage();
    await site.goto(SITE);
    await expect.poll(() => site.frames().some((f) => f.url().includes('/widget/frame'))).toBe(true);
    const frame = site.frames().find((f) => f.url().includes('/widget/frame')) as Frame;
    await site.evaluate(() => (window as unknown as { Omni: { open(): void } }).Omni.open());
    await frame.getByRole('button', { name: 'Empezar conversación' }).click();
    const composer = frame.getByRole('textbox', { name: 'Escribe un mensaje…' });
    await composer.fill(`Necesito cerrar esto ${stamp}`);
    await composer.press('Enter');

    await page.goto('/');
    await page
      .getByRole('link')
      .filter({ hasText: `Necesito cerrar esto ${stamp}` })
      .first()
      .click();
    await expect(page.getByRole('log').getByText(`Necesito cerrar esto ${stamp}`)).toBeVisible();
    await page.getByRole('button', { name: 'Tomar y responder' }).click();

    // Resolve asks first; the value goes with the resolve.
    await page.locator('header').getByRole('button', { name: 'Resolver' }).click();
    const dialog = page.getByRole('dialog', { name: 'Completa para resolver' });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Guardar y resolver' })).toBeDisabled();
    await dialog.getByRole('textbox', { name: attribute }).fill(reason);
    await dialog.getByRole('button', { name: 'Guardar', exact: true }).click();
    await dialog.getByRole('button', { name: 'Guardar y resolver' }).click();
    await expect(dialog).toBeHidden();
    await expect(page.locator('header').getByRole('button', { name: 'Reabrir' })).toBeVisible();
    await expect(page.getByText(reason, { exact: true })).toBeVisible();
  } finally {
    await visitorContext.close();
    await new Promise((resolve) => server.close(resolve));
  }
});
