import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0034 against the real backend: an admin creates an SLA policy, archives it,
// finds it among the archived ones and opens the SLA tab of the reports.

test('an admin creates an SLA policy, archives it and reads the SLA report', async ({ page }) => {
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  const name = `SLA e2e ${Date.now()}`;

  await page.getByRole('link', { name: 'SLA', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'SLA', level: 1 })).toBeVisible();
  await page.getByRole('button', { name: 'Nueva política' }).click();
  const dialog = page.getByRole('dialog', { name: 'Nueva política' });
  await dialog.getByLabel('Nombre').fill(name);
  await dialog.getByLabel('Primera respuesta', { exact: true }).fill('15');
  await dialog.getByLabel('Resolución', { exact: true }).fill('8');
  await dialog.getByLabel('Unidad de Resolución').selectOption('hours');
  await dialog.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Política creada.')).toBeVisible();
  const row = page.getByRole('row', { name: new RegExp(name) });
  await expect(row.getByText('1.ª resp. 15 min · Resol. 8 h')).toBeVisible();

  await page
    .getByRole('row', { name: new RegExp(name) })
    .getByRole('button', { name: `Archivar ${name}` })
    .click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Archivar' }).click();
  await expect(page.getByText('Política archivada.')).toBeVisible();
  await expect(page.getByRole('row', { name: new RegExp(name) })).toHaveCount(0);
  await page.getByLabel('Mostrar archivadas').check();
  await expect(page.getByRole('row', { name: new RegExp(name) }).getByText('Archivada')).toBeVisible();

  await page.goto('/reports?tab=sla');
  await expect(page.getByRole('tab', { name: 'SLA', selected: true })).toBeVisible();
  await expect(page.getByText('Cumplimiento', { exact: true })).toBeVisible();
});
