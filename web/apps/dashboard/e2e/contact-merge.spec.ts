import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0037 against the real backend: a duplicate phone offers the merge, the panel
// shows the picks, the merged contact's link leads to the one that stayed, and undo brings it back.

test('an admin merges two contacts from the duplicate notice and undoes it', async ({ page }) => {
  const stamp = Date.now();
  const keptName = `Cliente ${stamp}`;
  const otherName = `Cliente duplicado ${stamp}`;
  const phone = `+3461${String(stamp).slice(-7)}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // The duplicate, with the phone.
  await page.goto('/contacts');
  await page.getByRole('button', { name: 'Nuevo contacto' }).click();
  await page.getByLabel('Nombre').fill(otherName);
  await page.getByLabel('Teléfono').fill(phone);
  await page.getByRole('button', { name: 'Crear contacto' }).click();
  await expect(page.getByRole('heading', { name: otherName })).toBeVisible();
  const otherUrl = page.url();

  // The contact that stays, without a phone.
  await page.goto('/contacts');
  await page.getByRole('button', { name: 'Nuevo contacto' }).click();
  await page.getByLabel('Nombre').fill(keptName);
  await page.getByRole('button', { name: 'Crear contacto' }).click();
  await expect(page.getByRole('heading', { name: keptName })).toBeVisible();
  const keptUrl = page.url();

  // Typing the other's phone offers the merge.
  await page.getByLabel('Teléfono').fill(phone);
  await page.getByRole('button', { name: 'Guardar' }).click();
  await page.getByRole('button', { name: 'Unir con ese contacto' }).click();
  const panel = page.getByRole('dialog');
  await expect(panel.getByText('Conversaciones: 0')).toBeVisible();
  await expect(panel.getByRole('radio', { name: `Valor de Teléfono: ${phone}` })).toBeChecked();
  await panel.getByRole('button', { name: 'Unir contactos' }).click();
  await expect(panel).toHaveCount(0);
  await expect(page.getByText(new RegExp(`Se unió con ${otherName}`))).toBeVisible();
  await expect(page.getByLabel('Teléfono')).toHaveValue(phone);

  // The merged contact's link leads here, with a notice.
  await page.goto(otherUrl);
  await expect(page.getByRole('heading', { name: keptName })).toBeVisible();
  await expect(page.getByText(new RegExp(`${otherName} se unió con este contacto`))).toBeVisible();

  // Undo: the duplicate is a contact again, with its phone.
  await page.goto(keptUrl);
  await page.getByRole('button', { name: 'Deshacer' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Deshacer' }).click();
  await expect(page.getByText(/Unión deshecha/)).toBeVisible();
  await page.goto(otherUrl);
  await expect(page.getByRole('heading', { name: otherName })).toBeVisible();
  await expect(page.getByLabel('Teléfono')).toHaveValue(phone);
});
