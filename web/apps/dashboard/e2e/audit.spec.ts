import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0050 against the real backend: an admin creates an API key, finds it in the
// audit log with who did it, opens the detail, filters by the event and exports the CSV.

test('an admin finds a change in the audit log, filters it and exports it', async ({ page }) => {
  const name = `Auditada ${Date.now().toString(36)}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.goto('/settings/integrations');
  await page.getByRole('button', { name: 'Nueva clave' }).click();
  const create = page.getByRole('dialog');
  await create.getByLabel(/^Nombre/).fill(name);
  await create.getByRole('checkbox').check();
  await create.getByRole('button', { name: 'Crear clave' }).click();
  const secret = await create.getByLabel('Clave de API').inputValue();
  await create.getByRole('button', { name: 'Listo, la guardé' }).click();

  await page.getByRole('link', { name: 'Registro de auditoría' }).click();
  await expect(page.getByRole('heading', { name: 'Registro de auditoría', level: 1 })).toBeVisible();
  const row = page.getByRole('row').filter({ hasText: name });
  await expect(row.getByText('Creó una clave de API')).toBeVisible();

  await row.getByRole('button', { name: 'Ver el detalle de Creó una clave de API' }).click();
  const detail = page.getByRole('dialog');
  await expect(detail.getByText('read_only')).toBeVisible();
  await expect(detail.getByText(secret)).toHaveCount(0);
  await detail.getByRole('button', { name: 'Cerrar' }).click();
  await expect(detail).toBeHidden();

  // The detail dialog is titled "Detalle del evento", so the filter is found by its role.
  await page.getByRole('combobox', { name: 'Evento', exact: true }).click();
  await page.getByRole('option', { name: 'Creó una clave de API' }).click();
  await expect(page).toHaveURL(/action=apikey\.created/);
  await expect(row).toBeVisible();

  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Exportar CSV' }).click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/^omni-audit-log-\d{4}-\d{2}-\d{2}\.csv$/);
  await expect(page.getByText('Descargamos el registro filtrado')).toBeVisible();
});
