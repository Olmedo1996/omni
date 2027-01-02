import { expect, test } from '@playwright/test';

import { createCompany, newAccount, openSettings } from './helpers';

// Journey of spec 0066 against the real backend, in a company of its own so no other journey
// sees its rules: an admin turns CUIT/CUIL on, adds a rule of the company, tries a text and saves.

const PASSWORD = 'e2e-password-privacy';

test('an admin turns rules on, tries a text and saves them', async ({ page }) => {
  const email = await newAccount(page, `Priva ${Date.now()}`, PASSWORD);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await createCompany(page, `Privada E2E ${Date.now()}`);
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();

  await openSettings(page, 'Datos sensibles');
  await expect(page.getByRole('heading', { name: 'Datos sensibles', level: 1 })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: 'Tarjetas' })).toBeChecked();
  await page.getByRole('checkbox', { name: 'CUIT y CUIL' }).check();

  await page.getByRole('button', { name: 'Agregar regla' }).click();
  await page.getByLabel('Nombre').fill('Pedido');
  await page.getByLabel('Expresión').fill('PED-\\d{6}');

  await page.getByLabel('Texto de ejemplo').fill('CUIT 20-12345678-6, pedido PED-123456, tarjeta 4509 9535 6623 3704');
  await page.getByRole('button', { name: 'Probar' }).click();
  await expect(page.getByText('CUIT **-********-*, pedido **********, tarjeta **** **** **** 3704')).toBeVisible();
  await expect(page.getByText('Datos ocultos: tarjeta, CUIT o CUIL, Pedido')).toBeVisible();

  await page.getByRole('button', { name: 'Guardar', exact: true }).click();
  await expect(page.getByText('Guardado. Las reglas valen para lo que llega desde ahora.')).toBeVisible();
  await page.reload();
  await expect(page.getByRole('checkbox', { name: 'CUIT y CUIL' })).toBeChecked();
  await expect(page.getByLabel('Nombre')).toHaveValue('Pedido');
});
