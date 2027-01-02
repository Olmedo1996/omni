import { expect, test } from '@playwright/test';

import { login, newAgent, openSettings, useDemoCompany } from './helpers';

// Journey of spec 0056 against the real backend: an admin makes a custom role that adds the
// company reports to the agent's permissions, gives it to an agent, and the agent sees Informes.

test('an admin gives an agent a custom role and the agent gets its permission', async ({ page, browser }) => {
  const role = `Turno ${Date.now().toString(36)}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  const agent = await newAgent(page, browser);
  // Without the permission, Informes opens the agent's own metrics (spec 0087).
  await expect(agent.page.getByRole('link', { name: 'Informes', exact: true })).toHaveAttribute('href', '/reports/me');

  await openSettings(page, 'Roles');
  await expect(page.getByRole('heading', { name: 'Roles', level: 1 })).toBeVisible();
  await page.getByRole('button', { name: 'Crear rol' }).click();
  const create = page.getByRole('dialog', { name: 'Nuevo rol' });
  await create.getByLabel('Nombre').fill(role);
  await create.getByLabel('Ver los informes de toda la empresa').check();
  await create.getByRole('button', { name: 'Crear rol' }).click();
  await expect(create).toBeHidden();
  await expect(page.getByText(role)).toBeVisible();

  await openSettings(page, 'Miembros');
  await page.getByRole('combobox', { name: `Rol de ${agent.name}` }).click();
  await page.getByRole('option', { name: role }).click();
  await expect(page.getByRole('combobox', { name: `Rol de ${agent.name}` })).toHaveText(role);

  await agent.page.reload();
  await expect(agent.page.getByRole('link', { name: 'Informes', exact: true })).toHaveAttribute('href', '/reports');
  await agent.context.close();
});
