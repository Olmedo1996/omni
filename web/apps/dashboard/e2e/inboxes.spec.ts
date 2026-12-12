import AxeBuilder from '@axe-core/playwright';
import { expect, type Page, test } from '@playwright/test';

import { linkFromEmail, login, uniqueEmail, useDemoCompany, userMenu } from './helpers';

// Journeys of spec 0008 §11 against the real backend and worker. The backend runs with
// APP_ENV=development, so the fake channel `dev_fake` is registered ("Canal de prueba"): its token
// "invalid" is rejected and "down" simulates an unavailable channel.

const AGENT_PASSWORD = 'e2e-password-agent';

/** Axe violations that matter (serious or critical), the same bar as the shell journeys. */
async function seriousViolations(page: Page): Promise<string[]> {
  const { violations } = await new AxeBuilder({ page }).analyze();
  return violations
    .filter((v) => v.impact === 'serious' || v.impact === 'critical')
    .map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`);
}

/** The admin invites an agent by email and the agent creates the account from the link. */
async function newAgent(admin: Page, browser: import('@playwright/test').Browser) {
  const email = uniqueEmail('agent-inbox');
  const agentName = `Zoe ${Date.now()}`;
  await admin.getByRole('link', { name: 'Miembros' }).click();
  await admin.getByLabel('Email').fill(email);
  await admin.getByLabel('Rol', { exact: true }).selectOption('agent');
  await admin.getByRole('button', { name: 'Invitar' }).click();
  await expect(admin.getByRole('button', { name: `Revocar la invitación de ${email}` })).toBeVisible();

  const context = await browser.newContext({ locale: 'es-ES' });
  const page = await context.newPage();
  await page.goto(await linkFromEmail(admin, email, '/invite'));
  await page.getByLabel('Tu nombre').fill(agentName);
  await page.getByLabel('Contraseña').fill(AGENT_PASSWORD);
  await page.getByRole('button', { name: 'Crear cuenta y aceptar' }).click();
  // To the login, with the email filled in.
  await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
  await page.getByLabel('Contraseña', { exact: true }).fill(AGENT_PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  return { page, context, email, name: agentName };
}

test('an admin creates, configures, disconnects, reconnects and archives an inbox; an agent sees it only when added', async ({
  page,
  browser,
}) => {
  const stamp = Date.now();
  const account = `e2e-acct-${stamp}`;
  const name = `Ventas ${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  const agent = await newAgent(page, browser);

  // The agent is in no inbox yet.
  await agent.page.goto('/settings/inboxes');
  await expect(agent.page.getByText('Todavía no estás en ninguna bandeja.')).toBeVisible();
  await expect(agent.page.getByRole('link', { name: 'Nueva bandeja' })).toHaveCount(0);

  // The admin opens the wizard.
  await page.getByRole('link', { name: 'Bandejas' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
  expect(await seriousViolations(page), 'the list').toEqual([]);
  await page.getByRole('link', { name: 'Nueva bandeja' }).click();
  await page.getByLabel('Canal de prueba').check();
  await page.getByRole('button', { name: 'Siguiente' }).click();
  expect(await seriousViolations(page), 'the wizard').toEqual([]);

  // Rejected credentials: back to the account step, secret empty, account kept.
  await page.getByLabel('Cuenta').fill(account);
  await page.getByLabel('Token').fill('invalid');
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(name);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('button', { name: 'Crear bandeja' }).click();
  await expect(page.getByText(/El canal rechazó las credenciales/)).toBeVisible();
  await expect(page.getByLabel('Token')).toHaveValue('');
  await expect(page.getByLabel('Cuenta')).toHaveValue(account);

  // The right credentials; the agent is chosen as member.
  await page.getByLabel('Token').fill('secret-e2e-token');
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('checkbox', { name: new RegExp(agent.name) }).check();
  await page.getByRole('button', { name: 'Crear bandeja' }).click();
  await expect(page.getByRole('heading', { name })).toBeVisible();

  // Another attempt with the same account is told where it is, and nothing is shown of the secret.
  await page.goto('/settings/inboxes/new');
  await page.getByLabel('Canal de prueba').check();
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Cuenta').fill(account);
  await page.getByLabel('Token').fill('x');
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(`${name} otra`);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('button', { name: 'Crear bandeja' }).click();
  await expect(page.getByText(/ya tiene esta cuenta conectada/)).toBeVisible();
  await page.getByRole('link', { name: 'Ver la bandeja que la tiene' }).click();
  await expect(page.getByRole('heading', { name })).toBeVisible();

  // Settings: rename and save.
  await page.getByLabel('Nombre', { exact: true }).fill(`${name} B`);
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Guardado.')).toBeVisible();

  // Connection: the URL is shown, the credentials never.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByRole('textbox', { name: 'URL del webhook' })).toHaveValue(/\/webhooks\/dev_fake\//);
  await expect(page.getByText('secret-e2e-token')).toHaveCount(0);
  await page.getByRole('button', { name: 'Desconectar' }).click();
  await page.getByRole('button', { name: 'Sí, desconectar' }).click();
  await expect(page.getByText('Desconectada').first()).toBeVisible();

  // Reconnect: the account is prefilled, the secret empty.
  await expect(page.getByLabel('Cuenta')).toHaveValue(account);
  await expect(page.getByLabel('Token')).toHaveValue('');
  await page.getByLabel('Token').fill('another-secret');
  await page.getByRole('button', { name: 'Reconectar' }).click();
  await expect(page.getByText(/Reconectada\./)).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'URL del webhook' })).toHaveValue(/\/webhooks\/dev_fake\//);

  // The agent now sees the inbox, read-only.
  await agent.page.goto('/settings/inboxes');
  await agent.page.getByRole('link', { name: `Abrir ${name} B` }).click();
  await expect(agent.page.getByLabel('Nombre', { exact: true })).toBeDisabled();
  await agent.page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(agent.page.getByText('Solo un administrador ve los datos de la conexión.')).toBeVisible();

  // The language changes the whole screen without reloading.
  await page.getByRole('tab', { name: 'General' }).click();
  await userMenu(page).click();
  await page.getByRole('menuitemradio', { name: 'English' }).click();
  await expect(page.getByRole('tab', { name: 'Members' })).toBeVisible();
  await userMenu(page).click();
  await page.getByRole('menuitemradio', { name: 'Español' }).click();
  await expect(page.getByRole('tab', { name: 'Miembros' })).toBeVisible();

  // Archive: it leaves the list and frees the name.
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
  await expect(page.getByRole('link', { name: `Abrir ${name} B` })).toHaveCount(0);
  await page.getByLabel('Mostrar archivadas').check();
  await expect(page.getByRole('link', { name: `Abrir ${name} B` })).toBeVisible();

  // Leave the company as it was: the agent is removed.
  await page.goto('/settings/members');
  await page.getByRole('button', { name: `Quitar a ${agent.name}` }).click();
  await page.getByRole('button', { name: 'Sí, quitar' }).click();
  await expect(page.getByText(agent.email)).toHaveCount(0);
  await agent.context.close();
});

test('a channel that is down can be retried without losing what was typed', async ({ page }) => {
  const account = `e2e-down-${Date.now()}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  await page.goto('/settings/inboxes/new');
  await page.getByLabel('Canal de prueba').check();
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Cuenta').fill(account);
  await page.getByLabel('Token').fill('down');
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(`Caída ${account}`);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('button', { name: 'Crear bandeja' }).click();
  await expect(page.getByText(/No se pudo contactar con el canal/)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Reintentar' })).toBeVisible();
  // Nothing was saved: the list has no such inbox.
  await page.goto('/settings/inboxes');
  await expect(page.getByRole('link', { name: `Abrir Caída ${account}` })).toHaveCount(0);
});
