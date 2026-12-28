import { expect, test } from '@playwright/test';

import { createCompany, newAccount, openSettings } from './helpers';

// Journey of spec 0067 against the real backend, in a company of its own: an admin picks the
// currency, adds a product, finds it with the search and turns it off.

const PASSWORD = 'e2e-password-catalog';

test('an admin sets the currency and adds a product to the catalog', async ({ page }) => {
  const email = await newAccount(page, `Ventas ${Date.now()}`, PASSWORD);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await createCompany(page, `Catálogo E2E ${Date.now()}`);
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();

  await openSettings(page, 'Catálogo');
  await expect(page.getByRole('heading', { name: 'Catálogo', level: 1 })).toBeVisible();
  await expect(page.getByText('Todavía no hay productos')).toBeVisible();

  await page.getByRole('combobox', { name: 'Moneda de la empresa' }).click();
  await page.getByRole('option', { name: 'USD' }).click();
  await page.getByRole('button', { name: 'Guardar moneda' }).click();
  await expect(page.getByText('Moneda guardada.')).toBeVisible();

  await page.getByRole('button', { name: 'Nuevo producto' }).click();
  const panel = page.getByRole('dialog', { name: 'Nuevo producto' });
  await panel.getByLabel('Nombre').fill('Remera azul');
  await panel.getByLabel('Código').fill('REM-1');
  await panel.getByLabel('Precio').fill('25,50');
  await panel.getByRole('button', { name: 'Crear producto' }).click();
  const row = page.getByTestId('product-row').filter({ hasText: 'Remera azul' });
  await expect(row).toContainText('REM-1');
  await expect(row).toContainText('25,50');

  await page.getByRole('searchbox', { name: 'Buscar productos' }).fill('rem-1');
  await expect(page.getByTestId('product-row')).toHaveCount(1);

  await row.getByRole('button', { name: 'Remera azul' }).click();
  const edit = page.getByRole('dialog', { name: 'Editar producto' });
  await edit.getByRole('checkbox', { name: 'Se puede agregar a pedidos nuevos' }).uncheck();
  await edit.getByRole('button', { name: 'Guardar', exact: true }).click();
  await expect(edit.getByText('Producto guardado.')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('product-row')).toHaveCount(0);
  await page.getByRole('checkbox', { name: 'Mostrar desactivados' }).check();
  await expect(page.getByTestId('product-row').filter({ hasText: 'Remera azul' })).toContainText('Desactivado');
});
