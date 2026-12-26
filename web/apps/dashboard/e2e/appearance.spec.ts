import { expect, test } from '@playwright/test';

import { login, newAgent, openSettings, useDemoCompany } from './helpers';

// Spec 0057: an admin saves the company's look and someone else in it wears it.
test('the company look reaches everyone in the company', async ({ page, browser }) => {
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  const agent = await newAgent(page, browser);

  await openSettings(page, 'Apariencia');
  await expect(page.getByRole('heading', { name: 'Apariencia', level: 1 })).toBeVisible();
  // Starts from Omni's own look, so the journey can run again.
  await page.getByRole('button', { name: 'Volver al tema de Omni' }).click();
  await page.getByRole('button', { name: 'Guardar apariencia' }).click();
  await expect(page.getByText('Guardado. Todas las personas de la empresa ven el cambio.')).toBeVisible();

  await page.getByRole('button', { name: 'Usar #0f8a7e' }).click();
  await page.getByRole('combobox', { name: 'Redondeo' }).click();
  await page.getByRole('option', { name: 'Redondo' }).click();
  await page.getByRole('button', { name: 'Guardar apariencia' }).click();
  await expect(page.getByText('Guardado. Todas las personas de la empresa ven el cambio.')).toBeVisible();

  await agent.page.reload();
  await expect(agent.page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await expect
    .poll(() =>
      agent.page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--primary').trim()),
    )
    .toBe('#0f8a7e');
  await expect
    .poll(() =>
      agent.page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--radius').trim()),
    )
    .toBe('1rem');

  // Back to Omni's look for the other journeys.
  await page.getByRole('button', { name: 'Volver al tema de Omni' }).click();
  await page.getByRole('button', { name: 'Guardar apariencia' }).click();
  await expect(page.getByText('Guardado. Todas las personas de la empresa ven el cambio.')).toBeVisible();
  await agent.context.close();
});
