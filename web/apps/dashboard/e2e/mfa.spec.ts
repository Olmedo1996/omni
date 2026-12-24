import { createHmac } from 'node:crypto';

import { expect, test } from '@playwright/test';

import { createCompany, logout, newAccount } from './helpers';

// Journey of spec 0036 against the real backend: a new admin turns two-step sign-in on in the
// profile, signs in again with a backup code (remembering the browser, spec 0046), requires it for the company and sees it on the
// members page. It uses its own account, so the development user keeps signing in with only
// a password in the other journeys.

const PASSWORD = 'e2e-password-mfa';

/** The code an authenticator app would show now for a base32 secret (RFC 6238, SHA-1, 30 s). */
function totp(secret: string, at = Date.now()): string {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let bits = '';
  // The page shows the key in groups of four, as people type it into an app.
  for (const ch of secret.replace(/\s|=/g, '').toUpperCase()) bits += alphabet.indexOf(ch).toString(2).padStart(5, '0');
  const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => Number.parseInt(b, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
  const mac = createHmac('sha1', key).update(counter).digest();
  const off = (mac[mac.length - 1] as number) & 0x0f;
  return String((mac.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, '0');
}

test('an admin turns two-step sign-in on, signs in with a backup code and requires it', async ({ page }) => {
  const name = `Mia ${Date.now()}`;
  const email = await newAccount(page, name, PASSWORD);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await createCompany(page, `Acme MFA ${Date.now()}`);

  // Profile: password, the QR with its key, a code of the app, then the backup codes once.
  await page.goto('/settings/profile');
  const card = page.getByRole('region', { name: 'Verificación en dos pasos' });
  await expect(card.getByText('Desactivada', { exact: true })).toBeVisible();
  await card.getByRole('button', { name: 'Activar' }).click();
  await card.getByLabel('Contraseña actual').fill(PASSWORD);
  await card.getByRole('button', { name: 'Continuar' }).click();
  await expect(card.getByRole('img', { name: 'Código QR para tu app autenticadora' })).toBeVisible();
  const secret = ((await card.getByTestId('mfa-secret').textContent()) ?? '').trim();
  await card.getByLabel('Código de 6 dígitos').fill(totp(secret));
  await card.getByRole('button', { name: 'Verificar' }).click();
  const codes = card.getByRole('list', { name: 'Guarda tus códigos de respaldo' }).getByRole('listitem');
  await expect(codes).toHaveCount(10);
  const backup = ((await codes.first().textContent()) ?? '').trim();
  const another = ((await codes.nth(1).textContent()) ?? '').trim();
  await card.getByLabel('Los guardé en un lugar seguro').check();
  await card.getByRole('button', { name: 'Continuar' }).click();
  await expect(page.getByText('Verificación en dos pasos activada.')).toBeVisible();
  await expect(card.getByText('Activada', { exact: true })).toBeVisible();

  // The next sign-in asks for the second step; a backup code works once.
  await logout(page);
  await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page.getByRole('heading', { name: 'Verificación en dos pasos' })).toBeVisible();
  await page.getByRole('button', { name: 'Usar un código de respaldo' }).click();
  await page.getByLabel('Código de respaldo').fill(backup);
  // Spec 0046: remember this browser, so the next sign-in needs the password alone.
  await page.getByLabel('Recordar este dispositivo durante 30 días').check();
  await page.getByRole('button', { name: 'Verificar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();

  await logout(page);
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();

  // The profile lists it as this device, and forgetting it brings the code back.
  await page.goto('/settings/profile');
  const devices = page.getByRole('list', { name: 'Dispositivos recordados' });
  await expect(devices.getByText('Este dispositivo')).toBeVisible();
  await devices.getByRole('button', { name: /^Olvidar / }).click();
  await expect(page.getByText('Ese dispositivo volverá a pedir el código.')).toBeVisible();
  await logout(page);
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page.getByRole('heading', { name: 'Verificación en dos pasos' })).toBeVisible();
  await page.getByRole('button', { name: 'Usar un código de respaldo' }).click();
  await page.getByLabel('Código de respaldo').fill(another);
  await page.getByRole('button', { name: 'Verificar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();

  // The company requires it from now on; the only member already has it.
  await page.goto('/settings/security/sign-in');
  const require = page.getByLabel('Exigir verificación en dos pasos');
  await expect(require).toBeEnabled();
  await require.check();
  await page.getByRole('button', { name: 'Guardar', exact: true }).click();
  await expect(page.getByText('Guardado.')).toBeVisible();

  await page.goto('/settings/members');
  await expect(page.getByRole('columnheader', { name: '2 pasos' })).toBeVisible();
  await expect(page.getByRole('row').filter({ hasText: name }).getByText('Activada', { exact: true })).toBeVisible();
});
