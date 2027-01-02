import { expect, test } from '@playwright/test';

import { login, newAgent, useDemoCompany } from './helpers';

// Journey of spec 0033 against the real backend: an admin opens the reports, changes the range,
// downloads the agents' table, and an agent has «Mis métricas» but not the company's reports.

test('an admin reads the reports and downloads the agents table, and an agent only has their own numbers', async ({
  page,
  browser,
}) => {
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.getByRole('link', { name: 'Informes' }).click();
  await expect(page.getByRole('heading', { name: 'Informes', level: 1 })).toBeVisible();
  await expect(page.getByRole('region', { name: 'Ahora' })).toBeVisible();
  await expect(page.getByRole('button', { name: /Conversaciones nuevas/ })).toBeVisible();
  // When the days were last computed (the rollup job runs at start and every 30 s).
  await expect(page.getByText(/^(Actualizado|Aún sin calcular)/)).toBeVisible();

  // The range lives in the address.
  await page.getByRole('combobox', { name: 'Rango' }).click();
  await page.getByRole('option', { name: 'Últimos 7 días' }).click();
  await expect(page).toHaveURL(/range=7/);

  await page.getByRole('tab', { name: 'Agentes' }).click();
  await expect(page.getByRole('heading', { name: 'Agentes ahora' })).toBeVisible();
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Descargar CSV' }).click();
  expect((await download).suggestedFilename()).toMatch(/^omni-agents-\d{4}-\d{2}-\d{2}-\d{4}-\d{2}-\d{2}\.csv$/);

  const agent = await newAgent(page, browser);
  const nav = agent.page.getByRole('navigation', { name: 'Principal' });
  // Without the company's reports, Informes opens the agent's own metrics (spec 0087).
  await nav.getByRole('link', { name: 'Informes', exact: true }).click();
  await expect(nav.getByRole('link', { name: 'Mis métricas' })).toBeVisible();
  await expect(nav.getByRole('link', { name: 'Resumen' })).toHaveCount(0);
  await expect(agent.page.getByRole('heading', { name: 'Mis métricas', level: 1 })).toBeVisible();
  await expect(agent.page.getByRole('button', { name: /Resueltas/ })).toBeVisible();
  await agent.context.close();
});
