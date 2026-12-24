import { expect, test } from '@playwright/test';

import { createCompany, logout, newAccount } from './helpers';

// Journey of spec 0046 (passkeys) against the real backend, with Chromium's virtual
// authenticator standing in for the fingerprint reader: add a passkey in the profile, sign in
// with it alone, and use it as the second step after the password.

const PASSWORD = 'e2e-password-passkey';

test('a person adds a passkey and signs in with it, with and without the password', async ({ page }) => {
  // A new account, three sign-ins and two logouts: more than the default 30 s on a busy CI
  // runner.
  test.setTimeout(90_000);
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });

  const email = await newAccount(page, `Pia ${Date.now()}`, PASSWORD);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar', exact: true }).click();
  await expect(page).not.toHaveURL(/\/login/);
  // With a company each sign-in lands on the inbox, whose menu has "Cerrar sesión" (without one
  // it lands on /welcome, which has no menu).
  await createCompany(page, `Pia ${Date.now()}`);

  // Profile: the password, then the browser creates the passkey.
  await page.goto('/settings/profile');
  const card = page.getByRole('region', { name: 'Passkeys' });
  await card.getByRole('button', { name: 'Agregar passkey' }).click();
  await card.getByLabel('Contraseña actual').fill(PASSWORD);
  await card.getByRole('button', { name: 'Continuar' }).click();
  await expect(card.getByText('Passkey agregada.')).toBeVisible();
  await expect(card.getByRole('list', { name: 'Passkeys' }).getByRole('listitem')).toHaveCount(1);

  // Signing in without email nor password.
  await logout(page);
  await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
  await page.getByRole('button', { name: 'Iniciar sesión con una passkey' }).click();
  await expect(page).not.toHaveURL(/\/login/);

  // With a passkey the password alone asks for it as the second step.
  await logout(page);
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Verificación en dos pasos' })).toBeVisible();
  await expect(page.getByLabel('Código de 6 dígitos')).toHaveCount(0);
  await page.getByRole('button', { name: 'Usar una passkey' }).click();
  await expect(page).not.toHaveURL(/\/login/);

  // The profile shows when it was last used.
  await page.goto('/settings/profile');
  await expect(page.getByRole('region', { name: 'Passkeys' }).getByText(/último uso el/)).toBeVisible();
});
