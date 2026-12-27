import { expect, test } from '@playwright/test';

import { createCompany, newAccount, newAgent, openSettings } from './helpers';

// A 1 × 1 PNG: the smallest real image the server takes.
const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
);

const PASSWORD = 'e2e-password-appearance';

// Spec 0057: an admin saves the company's look and someone else in it wears it.
// Its own company: a colour saved in the demo company would reach the journeys that run beside
// this one (the inbox wizard's contrast check failed on it), and a failure here would leave it there.
test('the company look reaches everyone in the company', async ({ page, browser }) => {
  const email = await newAccount(page, `Alba ${Date.now()}`, PASSWORD);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await createCompany(page, `Apariencia E2E ${Date.now()}`);
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  const agent = await newAgent(page, browser);

  await openSettings(page, 'Apariencia');
  await expect(page.getByRole('heading', { name: 'Apariencia', level: 1 })).toBeVisible();

  await page.getByRole('button', { name: 'Usar #0f8a7e' }).click();
  await page.getByRole('combobox', { name: 'Redondeo' }).click();
  await page.getByRole('option', { name: 'Redondo' }).click();
  await page.getByRole('button', { name: 'Guardar apariencia' }).click();
  await expect(page.getByText('Guardado. Todas las personas de la empresa ven el cambio.')).toBeVisible();

  // A logo for light backgrounds goes on top of everyone's menu.
  await page
    .getByLabel('Logo para fondo claro')
    .setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG });
  // The upload goes through the API while the other journeys run, so it gets more than the default 5 s.
  await expect(page.getByRole('img', { name: 'Logo para fondo claro actual' })).toBeVisible({ timeout: 15_000 });

  await agent.page.reload();
  await expect(agent.page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await expect(agent.page.locator('[data-slot="sidebar-header"] img')).toHaveAttribute('src', /images\/logo_light\?v=/);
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

  // The logo can be taken away, and Omni's own look comes back.
  await page.getByRole('button', { name: 'Quitar el Logo para fondo claro' }).click();
  await expect(page.getByRole('img', { name: 'Logo para fondo claro actual' })).toHaveCount(0, { timeout: 15_000 });
  await page.getByRole('button', { name: 'Volver al tema de Omni' }).click();
  await page.getByRole('button', { name: 'Guardar apariencia' }).click();
  await expect(page.getByText('Guardado. Todas las personas de la empresa ven el cambio.')).toBeVisible();
  await agent.context.close();
});
