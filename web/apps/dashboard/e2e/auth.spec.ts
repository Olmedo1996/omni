import { expect, test } from '@playwright/test';

import { linkFromEmail, login, logout, uniqueEmail, userMenu } from './helpers';

// Journeys of spec 0003 §11 against the real backend, worker and Mailpit.

test('sign up, confirm by email, log in, close other sessions and log out', async ({ page, browser }) => {
  const email = uniqueEmail('signup');
  const password = 'e2e-password-signup';

  await page.goto('/signup');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Nombre').fill('Ana E2E');
  await page.getByLabel('Contraseña').fill(password);
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await expect(page.getByRole('heading', { name: 'Revisa tu correo' })).toBeVisible();

  // Before confirming, login says the email is not confirmed.
  await login(page, email, password);
  await expect(page.getByText('Confirma tu email antes de iniciar sesión.')).toBeVisible();

  const verifyLink = await linkFromEmail(page, email, '/verify-email');
  await page.goto(verifyLink);
  await expect(page.getByRole('heading', { name: 'Email confirmado' })).toBeVisible();
  // The token leaves the address bar as soon as the page opens.
  await expect(page).not.toHaveURL(/token=/);

  // A second browser logs in too, so there is "another session" to close.
  const other = await browser.newContext();
  const otherPage = await other.newPage();
  await login(otherPage, email, password);
  // A new account has no company yet (spec 0004): it lands on /welcome.
  await expect(otherPage.getByRole('heading', { name: 'Bienvenido/a' })).toBeVisible();

  await login(page, email, password);
  await expect(page.getByRole('heading', { name: 'Bienvenido/a' })).toBeVisible();
  // The profile is in the person's menu (spec 0057 §4).
  await userMenu(page).click();
  await page.getByRole('menuitem', { name: 'Perfil' }).click();
  const sessions = page.getByRole('region', { name: 'Sesiones activas' });
  await expect(sessions.getByRole('listitem')).toHaveCount(2);
  await sessions.getByRole('button', { name: 'Cerrar las demás sesiones' }).click();
  await expect(sessions.getByRole('listitem')).toHaveCount(1);
  await expect(sessions.getByText('Este navegador')).toBeVisible();

  // The other browser lost its session: its next request goes back to /login.
  await otherPage.reload();
  await expect(otherPage).toHaveURL(/\/login/);
  await other.close();

  await logout(page);
  await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
  await page.goto('/settings/profile');
  await expect(page).toHaveURL(/\/login\?redirect=/);
});

test('forgot password, reset by email and log in with the new password', async ({ page }) => {
  const email = uniqueEmail('reset');
  const first = 'e2e-password-first';
  const second = 'e2e-password-second';

  // An account to recover: sign up and confirm.
  await page.goto('/signup');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Nombre').fill('Reset E2E');
  await page.getByLabel('Contraseña').fill(first);
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await page.goto(await linkFromEmail(page, email, '/verify-email'));
  await expect(page.getByRole('heading', { name: 'Email confirmado' })).toBeVisible();

  await page.goto('/login');
  await page.getByRole('link', { name: 'He olvidado mi contraseña' }).click();
  await expect(page.getByRole('heading', { name: 'Recuperar contraseña' })).toBeVisible();
  await page.getByLabel('Email').fill(email);
  await page.getByRole('button', { name: 'Enviar enlace' }).click();
  await expect(page.getByText(/Si existe una cuenta con ese email/)).toBeVisible();

  await page.goto(await linkFromEmail(page, email, '/reset-password'));
  await expect(page.getByLabel('Contraseña nueva')).toBeVisible();
  // The token stays in memory only: it leaves the address bar as soon as the page opens.
  await expect(page).not.toHaveURL(/token=/);
  await page.getByLabel('Contraseña nueva').fill(second);
  await page.getByRole('button', { name: 'Guardar contraseña' }).click();
  await expect(page.getByRole('heading', { name: 'Contraseña cambiada' })).toBeVisible();

  await login(page, email, first);
  await expect(page.getByText('El email o la contraseña no son correctos.')).toBeVisible();
  await login(page, email, second);
  await expect(page.getByRole('heading', { name: 'Bienvenido/a' })).toBeVisible();
});
