import AxeBuilder from '@axe-core/playwright';
import { expect, type Locator, type Page, test } from '@playwright/test';

import {
  companyBlock,
  createCompany,
  linkFromEmail,
  login,
  newAccount,
  subjectOfEmail,
  uniqueEmail,
  useDemoCompany,
  userMenu,
} from './helpers';

// Journeys of spec 0006 §11 and §12. Whatever changes the language uses a new account: the
// language is saved in the account and the dev user is shared with the other journeys.

const PASSWORD = 'e2e-password-shell';

async function expectNoHorizontalScroll(page: Page) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth))
    .toBe(0);
}

test.describe('in a browser in English', () => {
  test.use({ locale: 'en-US' });

  test('the login is in English, changes to Spanish and stays after reloading', async ({ page }) => {
    await page.goto('/login');
    await expect(page.getByRole('heading', { name: 'Log in' })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await page.getByLabel('Email').fill('typed@example.com');

    await page.getByRole('button', { name: 'Language' }).click();
    await page.getByRole('menuitemradio', { name: 'Español' }).click();
    await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
    await expect(page.getByLabel('Email')).toHaveValue('typed@example.com');

    await page.reload();
    await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('lang', 'es');
  });

  test('signing up leaves account and email in English; a new language follows the account', async ({
    page,
    browser,
  }) => {
    const email = uniqueEmail('english');
    await page.goto('/signup');
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Name').fill('Eng E2E');
    await page.getByLabel('Password').fill(PASSWORD);
    await page.getByRole('button', { name: 'Create account' }).click();
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
    const link = await linkFromEmail(page, email, '/verify-email');
    expect(await subjectOfEmail(page, email)).toBe('Confirm your email for omni');
    await page.goto(link);
    await expect(page.getByRole('heading', { name: 'Email confirmed' })).toBeVisible();

    await page.goto('/login');
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await page.getByRole('button', { name: 'Log in' }).click();
    await expect(page.getByRole('heading', { name: 'Welcome' })).toBeVisible();
    await createCompany(page, 'English E2E');
    await page.goto('/settings/profile');
    await expect(page.getByRole('combobox', { name: 'Language' })).toHaveText('English');

    // From the menu: applied without reloading and saved in the account.
    const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith('/api/v1/me'));
    await userMenu(page).click();
    await page.getByRole('menuitemradio', { name: 'Español' }).click();
    expect((await saved).status()).toBe(200);
    await expect(page.getByRole('heading', { name: 'Tu cuenta' })).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Idioma' })).toHaveText('Español');

    // Another browser, also in English: the account wins after logging in.
    const other = await browser.newContext({ locale: 'en-US' });
    const second = await other.newPage();
    await second.goto('/login');
    await second.getByLabel('Email').fill(email);
    await second.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await second.getByRole('button', { name: 'Log in' }).click();
    await expect(second.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
    await other.close();
  });
});

test('the dark theme and the collapsed menu survive reloading, with and without a session', async ({ page }) => {
  await page.goto('/login');
  await page.getByRole('button', { name: 'Tema' }).click();
  await page.getByRole('menuitemradio', { name: 'Oscuro' }).click();
  await expect(page.locator('html')).toHaveClass(/dark/);
  // Painted dark from the start: the class is there before the application has loaded.
  await page.reload({ waitUntil: 'domcontentloaded' });
  expect(await page.evaluate(() => document.documentElement.classList.contains('dark'))).toBe(true);

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  const trigger = page.getByRole('button', { name: 'Mostrar u ocultar el menú' });
  await trigger.click();
  await expect(trigger).toHaveAttribute('aria-expanded', 'false');
  await page.reload();
  await expect(page.locator('html')).toHaveClass(/dark/);
  await expect(trigger).toHaveAttribute('aria-expanded', 'false');
  expect((await page.context().cookies()).map((c) => c.name)).not.toContain('sidebar_state');
});

test('with the menu collapsed its buttons are named and its errors are seen', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('omni.sidebar', 'collapsed'));
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await userMenu(page).focus();
  await expect(page.getByRole('tooltip')).toContainText('Dev');

  // Aborted before reaching the backend: the shared account keeps its language.
  await page.route('**/api/v1/me', (route) =>
    route.request().method() === 'PATCH' ? route.abort() : route.continue(),
  );
  await userMenu(page).click();
  await page.getByRole('menuitemradio', { name: 'English' }).click();
  const alert = page.getByRole('alert').filter({ hasText: 'No se pudo guardar el idioma' });
  await expect(alert).toBeInViewport({ ratio: 1 });
  expect((await alert.boundingBox())?.width).toBeGreaterThan(150);
});

test('with reduced motion nothing animates', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  const seconds = await page
    .locator('[data-slot="sidebar-gap"]')
    .evaluate((el) => Number.parseFloat(getComputedStyle(el).transitionDuration));
  expect(seconds).toBeLessThan(0.001);
});

/** Presses `key` until `target` has the focus, as a person without a mouse would. */
async function focusWith(page: Page, key: 'Tab' | 'Shift+Tab' | 'ArrowDown', target: Locator) {
  await expect(target).toBeVisible();
  for (let i = 0; i < 60; i++) {
    if (await target.evaluate((el) => el === document.activeElement)) return;
    await page.keyboard.press(key);
  }
  throw new Error(`${key} never reached ${target}`);
}

// One account for both, in order: sign-ups are rate limited (5 per half hour and address).
test.describe
  .serial('with a new account', () => {
    let email = '';

    test('every screen fits at 375 px and the closed menu is out of reach', async ({ page }) => {
      await page.setViewportSize({ width: 375, height: 740 });
      for (const path of ['/login', '/signup', '/forgot-password', '/verify-email', '/reset-password', '/invite']) {
        await page.goto(path);
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
        await expectNoHorizontalScroll(page);
      }
      await page.goto('/setup');
      await expect(page.getByRole('heading', { name: 'Configurar la instalación' })).toBeVisible();
      await expectNoHorizontalScroll(page);

      // A long email and company name are what usually breaks a narrow screen.
      email = await newAccount(page, 'Narrow screen with a rather long name', PASSWORD);
      await login(page, email, PASSWORD);
      await expect(page.getByRole('heading', { name: 'Bienvenido/a' })).toBeVisible();
      await expectNoHorizontalScroll(page);
      await createCompany(page, 'Distribuidora Internacional de Suministros E2E');

      for (const [path, heading] of [
        ['/', 'Bandeja'],
        ['/settings/profile', 'Tu cuenta'],
        ['/settings/general', 'Ajustes generales'],
        ['/settings/members', 'Miembros'],
      ] as const) {
        await page.goto(path);
        await expect(page.getByRole('heading', { name: heading, level: 1 })).toBeVisible();
        await expectNoHorizontalScroll(page);
        await expect(page.getByRole('link', { name: 'Ajustes', exact: true })).toHaveCount(0);
      }

      const trigger = page.getByRole('button', { name: 'Mostrar u ocultar el menú' });
      await trigger.click();
      await expect(page.getByRole('dialog', { name: 'Menú' })).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(page.getByRole('dialog')).toHaveCount(0);
      await expect(trigger).toBeFocused();
    });

    test('only with the keyboard: log in, switch company, language and theme, invite and log out', async ({ page }) => {
      await page.goto('/login');
      await focusWith(page, 'Tab', page.getByLabel('Email'));
      await page.keyboard.type(email);
      await focusWith(page, 'Tab', page.getByLabel('Contraseña', { exact: true }));
      await page.keyboard.type(PASSWORD);
      await page.keyboard.press('Enter');
      await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
      await createCompany(page, 'Segunda E2E');
      await page.goto('/');
      await expect(companyBlock(page).getByText('Segunda E2E')).toBeVisible();

      await focusWith(page, 'Tab', companyBlock(page).getByRole('button'));
      await page.keyboard.press('Enter');
      await focusWith(page, 'ArrowDown', page.getByRole('menuitemradio', { name: /Distribuidora/ }));
      await page.keyboard.press('Enter');
      await expect(companyBlock(page).getByText(/Distribuidora/)).toBeVisible();

      // The person's menu is at the foot of the rail, just before the company (spec 0057 §4).
      await focusWith(page, 'Shift+Tab', userMenu(page));
      await page.keyboard.press('Enter');
      await focusWith(page, 'ArrowDown', page.getByRole('menuitemradio', { name: 'Oscuro' }));
      await page.keyboard.press('Enter');
      await expect(page.locator('html')).toHaveClass(/dark/);

      await focusWith(page, 'Tab', userMenu(page));
      await page.keyboard.press('Enter');
      await focusWith(page, 'ArrowDown', page.getByRole('menuitemradio', { name: 'English' }));
      await page.keyboard.press('Enter');
      await expect(page.getByRole('heading', { name: 'Inbox' })).toBeVisible();

      // Settings is on the rail, before the person's menu; Members is in its column.
      await focusWith(page, 'Shift+Tab', page.getByRole('link', { name: 'Settings', exact: true }));
      await page.keyboard.press('Enter');
      await focusWith(page, 'Tab', page.getByRole('link', { name: 'Members', exact: true }));
      await page.keyboard.press('Enter');
      await expect(page.getByRole('heading', { name: 'Members', level: 1 })).toBeVisible();
      const invited = uniqueEmail('keyboard-invited');
      await focusWith(page, 'Tab', page.getByLabel('Email'));
      await page.keyboard.type(invited);
      await focusWith(page, 'Tab', page.getByRole('button', { name: 'Invite', exact: true }));
      await page.keyboard.press('Enter');
      await expect(page.getByRole('button', { name: `Revoke the invitation of ${invited}` })).toBeVisible();

      await focusWith(page, 'Tab', userMenu(page));
      await page.keyboard.press('Enter');
      await focusWith(page, 'ArrowDown', page.getByRole('menuitem', { name: 'Log out' }));
      await page.keyboard.press('Enter');
      await expect(page.getByRole('heading', { name: 'Log in' })).toBeVisible();
    });
  });

for (const theme of ['light', 'dark'] as const) {
  test(`no serious accessibility violations in the ${theme} theme`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.addInitScript((value) => localStorage.setItem('omni.theme', value), theme);

    const check = async (screen: string) => {
      const { violations } = await new AxeBuilder({ page }).analyze();
      const serious = violations
        .filter((v) => v.impact === 'serious' || v.impact === 'critical')
        .map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`);
      expect(serious, `${screen} (${theme})`).toEqual([]);
    };

    await page.goto('/login');
    await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
    await check('login');

    await login(page);
    await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
    await useDemoCompany(page);
    await check('inbox');

    await page.goto('/settings/profile');
    await expect(page.getByRole('list', { name: 'Sesiones activas' })).toBeVisible();
    await check('profile');

    await page.goto('/settings/members');
    await expect(page.getByRole('table')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Invitaciones' })).toBeVisible();
    await check('members');
  });
}
