import { expect, test } from '@playwright/test';

import { login, openSettings, useDemoCompany } from './helpers';

// Journey of spec 0022 §8 against the real backend and the fake OIDC provider (cmd/fakeoidc,
// started by scripts/e2e.sh): an admin connects the company's provider, tests and activates it,
// verifies the domain and turns on accounts on first sign-in; a new person of that domain then
// signs in with the provider, with no sign-up and no invitation.

const ISSUER = process.env.FAKE_OIDC_URL || 'http://127.0.0.1:9097';
const DOMAIN = 'acme.test';

test('a company connects its provider and a new person signs in with it', async ({ page, browser }) => {
  const stamp = Date.now();
  const name = `Acme SSO ${stamp}`;
  const person = { sub: `u-e2e-${stamp}`, email: `e2e-${stamp}@${DOMAIN}`, name: `Persona ${stamp}` };
  const added = await page.request.post(`${ISSUER}/_fake/users`, {
    data: { sub: person.sub, email: person.email, email_verified: true, name: person.name },
  });
  expect(added.ok()).toBeTruthy();

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  await openSettings(page, 'Inicio de sesión');
  await expect(page.getByRole('heading', { level: 1, name: 'Inicio de sesión' })).toBeVisible();

  // Add the provider with the fake's issuer and client.
  await page.getByRole('button', { name: 'Añadir proveedor' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('combobox', { name: 'Tipo de proveedor' }).click();
  await page.getByRole('option', { name: 'Otro proveedor OIDC' }).click();
  await dialog.getByLabel('Nombre en el botón').fill(name);
  await dialog.getByLabel('Issuer (URL del emisor)').fill(ISSUER);
  await dialog.getByLabel('Client ID').fill('omni-dev');
  await dialog.getByLabel('Client secret').fill('omni-dev-secret');
  await dialog.getByRole('button', { name: 'Añadir' }).click();
  await expect(dialog).toBeHidden();

  const row = page.getByRole('row').filter({ hasText: name });
  await expect(row.getByText('Borrador')).toBeVisible();
  await row.getByRole('button', { name: 'Comprobar conexión' }).click();
  await expect(page.getByText(/Conexión correcta/)).toBeVisible();

  // The admin's test sign-in goes through the provider and comes back marked as tested.
  await row.getByRole('button', { name: 'Probar inicio de sesión' }).click();
  await page.getByTestId('fake-user-u-ana').click();
  await expect(page.getByText('La prueba funcionó: el proveedor quedó probado y ya puedes activarlo.')).toBeVisible();
  await row.getByRole('button', { name: 'Activar' }).click();
  await expect(row.getByText('Activo')).toBeVisible();

  // Verify the domain (development verifies .test domains without DNS). A run before this one on
  // the same database may have verified it already.
  const domainItem = page.getByRole('listitem').filter({ hasText: DOMAIN });
  if ((await domainItem.count()) === 0) {
    await page.getByLabel('Dominio', { exact: true }).fill(DOMAIN);
    await page.getByRole('button', { name: 'Añadir dominio' }).click();
  }
  // The new item shows once the list reloads: isVisible does not wait, so before it the button
  // read as missing and the domain was never verified.
  const verify = domainItem.getByRole('button', { name: 'Verificar' });
  const verified = domainItem.getByText('Verificado');
  await expect(verify.or(verified)).toBeVisible();
  if (await verify.isVisible()) await verify.click();
  await expect(verified).toBeVisible();

  // Accounts are created on the first sign-in.
  const provision = page.getByRole('checkbox', {
    name: 'Crear la cuenta al primer inicio de sesión (sin registro ni invitación)',
  });
  if (!(await provision.isChecked())) await provision.check();
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Guardado.')).toBeVisible();

  // The new person signs in from the login page with their work email.
  const context = await browser.newContext();
  const guest = await context.newPage();
  await guest.goto('/login');
  await guest.getByRole('link', { name: 'Entrar con SSO' }).click();
  await guest.getByLabel('Email de trabajo').fill(person.email);
  await guest.getByRole('button', { name: 'Continuar' }).click();
  await guest.getByRole('link', { name: `Continuar con ${name}` }).click();
  await guest.getByTestId(`fake-user-${person.sub}`).click();
  await expect(guest.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await expect(guest.locator('[data-slot="sidebar-header"]').getByText('Agente')).toBeVisible();
  await context.close();

  // The provider now counts one linked person.
  await page.reload();
  await expect(
    page.getByRole('row').filter({ hasText: name }).getByRole('cell', { name: '1', exact: true }),
  ).toBeVisible();
});
