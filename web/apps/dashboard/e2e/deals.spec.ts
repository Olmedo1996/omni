import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0060 against the real backend: a deal is created from a contact page, shows on
// the board of the default pipeline, moves one stage with the keyboard and is marked as won.

test('a deal created from a contact moves on the board and is won', async ({ page }) => {
  const stamp = Date.now();
  const contact = `Comprador ${stamp}`;
  const title = `Plan anual ${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.getByRole('link', { name: 'Contactos' }).click();
  await page.getByRole('button', { name: 'Nuevo contacto' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(contact);
  await page.getByRole('button', { name: 'Crear contacto' }).click();
  await expect(page.getByRole('heading', { name: contact })).toBeVisible();

  // From the contact page: the contact is already chosen.
  await page.getByRole('button', { name: 'Nueva oportunidad' }).click();
  const form = page.getByRole('dialog', { name: 'Nueva oportunidad' });
  await form.getByLabel('Título').fill(title);
  await form.getByLabel('Valor').fill('1500');
  await form.getByRole('button', { name: 'Crear oportunidad' }).click();
  await expect(page.getByTestId('deal-row').filter({ hasText: title })).toBeVisible();

  // The board of the default pipeline, created the first time.
  await page.getByRole('link', { name: 'Ventas', exact: true }).click();
  await page.getByRole('link', { name: 'Embudo', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Embudo', level: 1 })).toBeVisible();
  const card = page.getByTestId('deal-card').filter({ hasText: title });
  await expect(
    page.getByRole('region', { name: 'Nuevo' }).getByTestId('deal-card').filter({ hasText: title }),
  ).toBeVisible();

  await card.focus();
  await page.keyboard.press('Alt+ArrowRight');
  await expect(
    page.getByRole('region', { name: 'Calificado' }).getByTestId('deal-card').filter({ hasText: title }),
  ).toBeVisible();

  await card.click();
  const sheet = page.getByRole('dialog', { name: title });
  await sheet.getByRole('button', { name: 'Marcar ganada' }).click();
  await expect(sheet.getByText('Ganada', { exact: true })).toBeVisible();
  await expect(sheet.getByText(/la marcó ganada/)).toBeVisible();
  await page.keyboard.press('Escape');

  await page.getByRole('button', { name: 'Mostrar Ganada' }).click();
  await expect(
    page.getByRole('region', { name: 'Ganada' }).getByTestId('deal-card').filter({ hasText: title }),
  ).toBeVisible();
});
