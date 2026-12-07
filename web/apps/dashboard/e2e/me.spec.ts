import { expect, test } from '@playwright/test';

import { DEV_EMAIL, login } from './helpers';

test('greets the development user after logging in', async ({ page }) => {
  // Without a session the guard sends to /login and back to / after logging in (spec 0003).
  await page.goto('/');
  await expect(page).toHaveURL(/\/login\?redirect=/);
  await login(page);
  await expect(page.getByRole('heading', { name: 'Hola, Dev' })).toBeVisible();
  await expect(page.getByText(DEV_EMAIL)).toBeVisible();
});
