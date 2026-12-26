import { expect, test } from '@playwright/test';

import { login, newAgent, openSettings, useDemoCompany } from './helpers';

// Journey of spec 0019 §8 against the real backend: an admin creates a team and adds an agent,
// who then finds it in the Teams section of the menu; the admin renames it and deletes it.

test('an admin creates a team and adds an agent, who sees it in the menu', async ({ page, browser }) => {
  const name = `Facturación ${Date.now()}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  const agent = await newAgent(page, browser);

  // Agents have no settings entry for teams.
  const agentNav = agent.page.getByRole('navigation', { name: 'Principal' });
  await agentNav.getByRole('link', { name: 'Ajustes', exact: true }).click();
  await expect(agentNav.getByRole('link', { name: 'Miembros', exact: true })).toBeVisible();
  await expect(agentNav.getByRole('link', { name: 'Equipos', exact: true })).toHaveCount(0);
  await agent.page.goto('/');

  await openSettings(page, 'Equipos');
  await expect(page.getByRole('heading', { level: 1, name: 'Equipos' })).toBeVisible();
  await page.getByRole('button', { name: 'Nuevo equipo' }).click();
  await page.getByRole('dialog').getByLabel('Nombre').fill(name);
  await page.getByRole('dialog').getByRole('button', { name: 'Crear equipo' }).click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();

  await page.getByRole('combobox', { name: 'Añadir a una persona' }).click();
  await page.getByRole('option', { name: agent.name }).click();
  await page.getByRole('button', { name: 'Añadir' }).click();
  // The row's remove button carries the full name, so it identifies the new member's row alone.
  await expect(page.getByRole('button', { name: `Quitar a ${agent.name}`, exact: true })).toBeVisible();

  // The agent finds the team under Teams and opens its view of the inbox.
  await agent.page.reload();
  const nav = agent.page.getByRole('navigation', { name: 'Principal' });
  await nav.getByRole('link', { name }).click();
  await expect(agent.page.getByRole('heading', { level: 1, name })).toBeVisible();
  await expect(agent.page).toHaveURL(/team=/);

  // A second team with the same name, in other capitals, is refused.
  await page.getByRole('link', { name: 'Volver a los equipos' }).click();
  await page.getByRole('button', { name: 'Nuevo equipo' }).click();
  await page.getByRole('dialog').getByLabel('Nombre').fill(name.toUpperCase());
  await page.getByRole('dialog').getByRole('button', { name: 'Crear equipo' }).click();
  await expect(page.getByRole('dialog').getByText('Ya hay un equipo con ese nombre.')).toBeVisible();
  await page.keyboard.press('Escape');

  // Delete it.
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Borrar equipo' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Sí, borrar' }).click();
  await expect(page.getByRole('link', { name: `Abrir ${name}` })).toHaveCount(0);

  await agent.context.close();
});
