import { expect, type Page } from '@playwright/test';

// The development user that `omni api|all` creates with APP_ENV=development (spec 0003 §4).
export const DEV_EMAIL = 'dev@omni.local';
export const DEV_PASSWORD = process.env.DEV_USER_PASSWORD || 'omni-dev-password';

// Mailpit's HTTP API (docker compose: http://localhost:8025; CI: a service on the same port).
const MAILPIT = process.env.MAILPIT_URL || 'http://localhost:8025';

export async function login(page: Page, email = DEV_EMAIL, password = DEV_PASSWORD) {
  await page.goto('/login');
  await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Entrar' }).click();
}

interface MailpitList {
  messages: { ID: string; Subject: string }[];
}

/**
 * Waits for the newest email to `to` whose subject matches, and returns the first link of its
 * text body that points to `path` (e.g. /verify-email).
 */
export async function linkFromEmail(page: Page, to: string, path: string): Promise<string> {
  let link = '';
  await expect
    .poll(
      async () => {
        const list = await page.request.get(`${MAILPIT}/api/v1/search`, { params: { query: `to:"${to}"` } });
        if (!list.ok()) return '';
        const { messages } = (await list.json()) as MailpitList;
        for (const m of messages) {
          const msg = await page.request.get(`${MAILPIT}/api/v1/message/${m.ID}`);
          const text = ((await msg.json()) as { Text: string }).Text;
          const found = new RegExp(`https?://[^\\s]+${path}\\?token=[A-Za-z0-9_-]+`).exec(text);
          if (found) {
            link = found[0];
            return link;
          }
        }
        return '';
      },
      { timeout: 20_000, message: `no email to ${to} with a ${path} link` },
    )
    .not.toBe('');
  return link;
}

/** An email nobody used before, so each run signs up a new account. */
export function uniqueEmail(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
}

export const DEMO_OPTION = 'Empresa demo · Administrador/a';

/** Makes "Empresa demo" the dev user's active company (other journeys may leave another one). */
export async function useDemoCompany(page: Page) {
  await page.getByLabel('Empresa', { exact: true }).selectOption({ label: DEMO_OPTION });
  await expect(page.getByRole('option', { name: DEMO_OPTION, selected: true })).toBeAttached();
}
