import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0038 against the real backend: an admin creates a contact attribute, sets its
// value on a contact, filters the contacts list by it and saves the filter as a view.

test('an admin creates an attribute, sets a value, filters by it and saves the view', async ({ page }) => {
  const stamp = Date.now();
  const attribute = `Pedido ${stamp}`;
  const contact = `Cliente atributos ${stamp}`;
  const value = `A-${stamp}`;
  const view = `Vista ${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // Settings → Attributes: the key is proposed from the name.
  await page.getByRole('link', { name: 'Atributos', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Atributos', level: 1 })).toBeVisible();
  await page.getByRole('button', { name: 'Nuevo atributo' }).click();
  const panel = page.getByRole('dialog', { name: 'Nuevo atributo' });
  await panel.getByLabel('Nombre visible').fill(attribute);
  await expect(panel.getByLabel('Clave')).toHaveValue(`pedido_${stamp}`);
  await panel.getByRole('button', { name: 'Crear atributo' }).click();
  await expect(page.getByText('Atributo creado.')).toBeVisible();
  await expect(page.getByRole('row', { name: new RegExp(attribute) })).toBeVisible();

  // A contact, and its value set in place.
  await page.getByRole('link', { name: 'Contactos', exact: true }).click();
  await page.getByRole('button', { name: 'Nuevo contacto' }).click();
  await page.getByLabel('Nombre').fill(contact);
  await page.getByRole('button', { name: 'Crear contacto' }).click();
  await expect(page.getByRole('heading', { name: contact })).toBeVisible();
  await page.getByRole('button', { name: `Agregar ${attribute}` }).click();
  const input = page.getByRole('textbox', { name: attribute });
  await input.fill(value);
  await input.locator('xpath=ancestor::form[1]').getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText(value, { exact: true })).toBeVisible();

  // The list filtered by the attribute: the condition shows as a chip and goes in the address.
  await page.getByRole('link', { name: 'Contactos', exact: true }).click();
  await page.getByRole('button', { name: 'Filtrar' }).click();
  const builder = page.getByRole('dialog', { name: 'Filtrar' });
  await builder.getByRole('button', { name: 'Agregar condición' }).click();
  await builder.getByRole('combobox', { name: 'Campo' }).click();
  await page.getByRole('option', { name: attribute }).click();
  await builder.getByRole('textbox', { name: 'Valor' }).fill(value);
  await builder.getByRole('button', { name: 'Aplicar' }).click();
  await expect(
    page.getByRole('list', { name: 'Filtros aplicados' }).getByText(`${attribute} contiene ${value}`),
  ).toBeVisible();
  await expect(page).toHaveURL(/filter=/);
  await expect(page.getByRole('link', { name: new RegExp(contact) })).toBeVisible();

  // Saved as a view, which shows above the list.
  await page.getByRole('button', { name: 'Guardar vista' }).click();
  const save = page.getByRole('dialog', { name: 'Guardar vista' });
  await save.getByLabel('Nombre').fill(view);
  await save.getByRole('button', { name: 'Guardar' }).click();
  await expect(
    page.getByRole('navigation', { name: 'Vistas de contactos' }).getByRole('button', { name: view, exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('navigation', { name: 'Vistas de contactos' }).getByRole('button', { name: view, exact: true }),
  ).toHaveAttribute('aria-pressed', 'true');
});
