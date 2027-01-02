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

// Spec 0065: an Argentine mobile written with 15 and the WhatsApp form of the same number are
// one phone, and the possible duplicates page carries the automatic merge setting.
test('equivalent phones are one contact and the duplicates page has the setting', async ({ page }) => {
  const stamp = Date.now();
  // A Buenos Aires mobile never starts with 15, which is the mobile prefix itself: the last
  // digits of the time would start with it for a quarter of an hour every day.
  const number = `4${String(stamp).slice(-7)}`;
  const name = `Cliente AR ${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.goto('/contacts');
  await page.getByRole('button', { name: 'Nuevo contacto' }).click();
  await page.getByLabel('Nombre').fill(name);
  await page.getByLabel('Teléfono').fill(`+54 11 15 ${number.slice(0, 4)}-${number.slice(4)}`);
  await page.getByRole('button', { name: 'Crear contacto' }).click();
  await expect(page.getByRole('heading', { name })).toBeVisible();

  // The same number as WhatsApp writes it is refused, with the way to the other contact.
  await page.goto('/contacts');
  await page.getByRole('button', { name: 'Nuevo contacto' }).click();
  await page.getByLabel('Nombre').fill(`${name} bis`);
  await page.getByLabel('Teléfono').fill(`+54911${number}`);
  await page.getByRole('button', { name: 'Crear contacto' }).click();
  await expect(page.getByText('Ya hay otro contacto con ese email o teléfono.')).toBeVisible();

  await page.goto('/contacts');
  await page.getByRole('link', { name: 'Posibles duplicados' }).click();
  await expect(page.getByRole('heading', { name: 'Posibles duplicados' })).toBeVisible();
  const auto = page.getByRole('checkbox', { name: 'Unir solos los contactos con datos probados' });
  await expect(auto).not.toBeChecked();
  await auto.click();
  await expect(auto).toBeChecked();
  await page.reload();
  await expect(auto).toBeChecked();
  await auto.click();
  await expect(auto).not.toBeChecked();
});
