import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0052 against the real backend: the page with a person's reminders opens from
// the sidebar and switches between its tabs. Creating one needs a conversation, which the
// integration tests cover (internal/bootstrap/reminders_integration_test.go).

test('a person opens Mis recordatorios and moves between its tabs', async ({ page }) => {
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.getByRole('link', { name: 'Recordatorios', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Mis recordatorios', level: 1 })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Pendientes', selected: true })).toBeVisible();
  await page.getByRole('tab', { name: 'Hechos' }).click();
  await expect(page.getByRole('tab', { name: 'Hechos', selected: true })).toBeVisible();
});
