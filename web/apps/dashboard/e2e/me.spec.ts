import { expect, test } from '@playwright/test';

test('greets the development user', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Hola, Dev' })).toBeVisible();
  await expect(page.getByText('dev@omni.local')).toBeVisible();
});
