import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0049 against the real backend: an admin turns on the help center, adds a
// category and shows an article there; a customer (another browser, with an ordinary user agent
// because headless reads do not count) opens it, searches it and votes; the admin then sees the
// reader and the vote on the article.

const CUSTOMER_UA =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36';

test('an admin publishes the help center and a customer reads, searches and votes', async ({ page, browser }) => {
  const word = `zh${Date.now().toString(36)}`;
  const slug = `e2e-${word}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // An article, published at once.
  await page.goto('/automation/knowledge');
  await page.getByRole('button', { name: 'Nuevo artículo' }).click();
  let dialog = page.getByRole('dialog', { name: 'Nuevo artículo' });
  await dialog.getByLabel('Título').fill(`Envíos ${word}`);
  await dialog.getByLabel('Texto').fill(`Enviamos a todo el país en **48 horas**. Código ${word}.`);
  await dialog.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Guardado en la base.')).toBeVisible();

  // The help center: its address, on, and a category.
  await page.getByRole('link', { name: /Centro de ayuda/ }).click();
  await expect(page.getByRole('heading', { name: 'Centro de ayuda', level: 1 })).toBeVisible();
  await page.getByLabel('Dirección', { exact: true }).fill(slug);
  await page.getByLabel('Publicar el centro de ayuda').check();
  await page.getByRole('button', { name: 'Guardar', exact: true }).click();
  await expect(page.getByText('Centro de ayuda guardado.')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Abrir' })).toHaveAttribute('href', new RegExp(`/help/${slug}$`));
  await page.getByLabel('Nombre de la categoría').fill(`Despachos ${word}`);
  await page.getByRole('button', { name: 'Agregar categoría' }).click();
  await expect(page.getByRole('list', { name: 'Categorías' }).getByText(`Despachos ${word}`)).toBeVisible();

  // The article goes into that category and is shown.
  await page.goto('/automation/knowledge');
  await page.getByRole('button', { name: `Editar Envíos ${word}` }).click();
  dialog = page.getByRole('dialog');
  const place = dialog.getByRole('region', { name: 'Centro de ayuda' });
  await place.getByLabel('Mostrar en el centro de ayuda').check();
  await place.getByRole('combobox', { name: 'Categoría' }).click();
  await page.getByRole('option', { name: `Despachos ${word}` }).click();
  await place.getByRole('button', { name: 'Guardar' }).click();
  const link = dialog.getByRole('link', { name: new RegExp(`/help/${slug}/a/envios-${word}`) });
  await expect(link).toBeVisible();
  const articleUrl = (await link.getAttribute('href')) ?? '';
  await page.keyboard.press('Escape');
  await expect(
    page.getByRole('row', { name: new RegExp(`Envíos ${word}`) }).getByText('Público', { exact: true }),
  ).toBeVisible();

  // A customer reads it, finds it by search and votes.
  const customer = await browser.newContext({ userAgent: CUSTOMER_UA, locale: 'es-ES' });
  try {
    const reader = await customer.newPage();
    await reader.goto(new URL(articleUrl).pathname);
    await expect(reader.getByRole('heading', { name: `Envíos ${word}`, level: 1 })).toBeVisible();
    await expect(reader.locator('strong', { hasText: '48 horas' })).toBeVisible();
    await reader.getByRole('button', { name: 'Sí', exact: true }).click();
    await expect(reader.getByText('¡Gracias por tu respuesta!')).toBeVisible();

    await reader.goto(`/help/${slug}`);
    await expect(reader.getByRole('link', { name: `Despachos ${word}` })).toBeVisible();
    await reader.getByRole('searchbox').fill(word);
    await reader.getByRole('button', { name: 'Buscar', exact: true }).click();
    await expect(reader.getByRole('link', { name: new RegExp(`Envíos ${word}`) })).toBeVisible();

    const missing = await reader.goto(`/help/${slug}/a/no-existe-${word}`);
    expect(missing?.status()).toBe(404);
  } finally {
    await customer.close();
  }

  // The admin sees the reader and the vote.
  await page.reload();
  await page.getByRole('button', { name: `Editar Envíos ${word}` }).click();
  const stats = page.getByRole('dialog').getByLabel('Últimos 30 días');
  await expect(stats.getByText('1', { exact: true })).toBeVisible();
  await expect(stats.getByText('100 %')).toBeVisible();
  await expect(stats.getByText('1 sí · 0 no')).toBeVisible();
});
