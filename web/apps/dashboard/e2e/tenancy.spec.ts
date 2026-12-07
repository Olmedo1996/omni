import { expect, test } from '@playwright/test';

import { DEMO_OPTION, DEV_EMAIL, linkFromEmail, login, uniqueEmail, useDemoCompany } from './helpers';

// Journeys of spec 0004 §11 against the real backend, worker and Mailpit. The backend runs with
// APP_ENV=development, so the installation already has "Empresa demo" (dev@omni.local is admin).

test('the development user enters "Empresa demo" as admin', async ({ page }) => {
  await login(page);
  await expect(page.getByRole('heading', { name: 'Hola, Dev' })).toBeVisible();
  await expect(page.getByLabel('Empresa')).toHaveValue(/.+/);
  await expect(page.getByRole('option', { name: 'Empresa demo · Administrador/a' })).toBeAttached();
});

test('invite by email, create the account from the link, then remove the member', async ({ page, browser }) => {
  const email = uniqueEmail('invited');
  const password = 'e2e-password-invited';

  // The admin invites.
  await login(page);
  await expect(page.getByRole('heading', { name: 'Hola, Dev' })).toBeVisible();
  await useDemoCompany(page);
  await page.getByRole('link', { name: 'Miembros' }).click();
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Rol', { exact: true }).selectOption('agent');
  await page.getByRole('button', { name: 'Invitar' }).click();
  await expect(page.getByRole('button', { name: `Revocar la invitación de ${email}` })).toBeVisible();

  // The invited person opens the link in another browser, without an account.
  const link = await linkFromEmail(page, email, '/invite');
  const invited = await browser.newContext();
  const other = await invited.newPage();
  await other.goto(link);
  await expect(other.getByText(/te invita a/)).toContainText('Empresa demo');
  await expect(other).not.toHaveURL(/token=/);
  await other.getByLabel('Tu nombre').fill('Zoe E2E');
  await other.getByLabel('Contraseña').fill(password);
  await other.getByRole('button', { name: 'Crear cuenta y aceptar' }).click();

  // To the login with the email filled in; the account is confirmed already.
  await expect(other.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
  await expect(other.getByLabel('Email')).toHaveValue(email);
  await other.getByLabel('Contraseña', { exact: true }).fill(password);
  await other.getByRole('button', { name: 'Entrar' }).click();
  await expect(other.getByRole('heading', { name: 'Hola, Zoe E2E' })).toBeVisible();
  await expect(other.getByRole('option', { name: 'Empresa demo · Agente' })).toBeAttached();

  // An agent sees the members but no admin actions.
  await other.getByRole('link', { name: 'Miembros' }).click();
  await expect(other.getByText(DEV_EMAIL)).toBeVisible();
  await expect(other.getByRole('button', { name: /^Quitar a/ })).toHaveCount(0);

  // The admin removes her; her next navigation finds no company and goes to /welcome.
  await page.reload();
  await page.getByRole('button', { name: 'Quitar a Zoe E2E' }).click();
  await page.getByRole('button', { name: 'Sí, quitar' }).click();
  await expect(page.getByText(email)).toHaveCount(0);

  await other.goto('/');
  await expect(other.getByRole('heading', { name: 'Bienvenido/a' })).toBeVisible();
  await invited.close();
});

test('/setup only works on an installation without companies', async ({ page }) => {
  const status = await page.request.get('/api/v1/setup');
  const { available } = (await status.json()) as { available: boolean };
  await page.goto('/setup');
  if (!available) {
    // The development installation has "Empresa demo": /setup is closed.
    await expect(page.getByText(/ya está configurada/)).toBeVisible();
    return;
  }
  // An empty database (not the development one): the form is there and needs the code of the log.
  await expect(page.getByLabel('Código de instalación')).toBeVisible();
});

test('a tab left on another company saves nothing there and reloads the active one', async ({ page, context }) => {
  await login(page);
  await expect(page.getByRole('heading', { name: 'Hola, Dev' })).toBeVisible();
  await useDemoCompany(page);
  await page.getByRole('link', { name: 'Empresa', exact: true }).click();
  await expect(page.getByLabel('Nombre')).toHaveValue('Empresa demo');

  // Another tab of the same browser creates a company, which becomes the session's active one.
  const other = await context.newPage();
  await other.goto('/');
  const csrf = (await context.cookies()).find((c) => c.name.endsWith('omni_csrf'))?.value ?? '';
  const name = `Otra E2E ${Date.now()}`;
  const created = await other.request.post('/api/v1/tenants', {
    headers: { 'X-CSRF-Token': csrf, Origin: new URL(other.url()).origin },
    data: { name, time_zone: 'Europe/Madrid' },
  });
  expect(created.status()).toBe(201);
  const { id } = (await created.json()) as { id: string };

  // The first tab still shows "Empresa demo": saving is refused and it moves to the active company.
  await page.getByLabel('Nombre').fill('No debería guardarse');
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByLabel('Empresa', { exact: true })).toHaveValue(id);
  await expect(page.getByRole('option', { name: DEMO_OPTION })).toBeAttached();

  // Back to "Empresa demo", the last used company the other journeys expect.
  await useDemoCompany(page);
  await other.close();
});
