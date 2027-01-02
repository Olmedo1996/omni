import { type Browser, expect, type Page } from '@playwright/test';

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

export const DEMO_COMPANY = 'Empresa demo';
export const DEMO_OPTION = `${DEMO_COMPANY} · Administrador/a`;

/** The company block at the top of the menu. */
export const companyBlock = (page: Page) => page.locator('[data-slot="sidebar-header"]');

/** The button of the user menu, at the bottom of the menu. */
export const userMenu = (page: Page) => page.locator('[data-slot="sidebar-footer"] [data-sidebar="menu-button"]');

export async function logout(page: Page) {
  await userMenu(page).click();
  await page.getByRole('menuitem', { name: 'Cerrar sesión' }).click();
}

/** Makes "Empresa demo" the dev user's active company (other journeys may leave another one). */
export async function useDemoCompany(page: Page) {
  const block = companyBlock(page);
  await expect(block.getByText(/Administrador|Supervisor|Agente/)).toBeVisible();
  const demo = block.getByText(DEMO_COMPANY, { exact: true });
  // With a single company there is nothing to choose.
  if (!(await demo.isVisible())) {
    await block.getByRole('button').click();
    await page.getByRole('menuitemradio', { name: DEMO_OPTION }).click();
  }
  await expect(demo).toBeVisible();
}

/** Signs up and confirms a new account, in Spanish. */
export async function newAccount(page: Page, name: string, password: string): Promise<string> {
  const email = uniqueEmail(name.toLowerCase().replaceAll(' ', '-'));
  await page.goto('/signup');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Nombre').fill(name);
  await page.getByLabel('Contraseña').fill(password);
  await page.getByRole('button', { name: 'Crear cuenta' }).click();
  await page.goto(await linkFromEmail(page, email, '/verify-email'));
  await expect(page.getByRole('heading', { name: 'Email confirmado' })).toBeVisible();
  return email;
}

/** Creates a company with the session of the page, as /welcome would. */
export async function createCompany(page: Page, name: string): Promise<string> {
  const csrf = (await page.context().cookies()).find((c) => c.name.endsWith('omni_csrf'))?.value ?? '';
  const created = await page.request.post('/api/v1/tenants', {
    headers: { 'X-CSRF-Token': csrf, Origin: new URL(page.url()).origin },
    data: { name, time_zone: 'Europe/Madrid' },
  });
  expect(created.status()).toBe(201);
  return ((await created.json()) as { id: string }).id;
}

/**
 * Signs in as a new admin of a new company of their own, for a journey that changes company
 * settings another journey also changes (the AI settings of the demo company, for example):
 * running side by side, they would overwrite each other. Returns the admin's email. `name` starts
 * the email address, so it takes plain ASCII letters: with an accent the confirmation email never
 * arrived.
 */
export async function signInToOwnCompany(page: Page, name: string, password: string): Promise<string> {
  const email = await newAccount(page, name, password);
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await createCompany(page, `${name} E2E`);
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  return email;
}

/** The subject of the newest email to `to`. */
export async function subjectOfEmail(page: Page, to: string): Promise<string> {
  const list = await page.request.get(`${MAILPIT}/api/v1/search`, { params: { query: `to:"${to}"` } });
  return ((await list.json()) as MailpitList).messages[0]?.Subject ?? '';
}

/** The section of the rail of the pages that are not under Ajustes (spec 0087). */
const SECTION_OF: Record<string, string> = {
  SLA: 'Automatización e IA',
  Reglas: 'Automatización e IA',
  Respuestas: 'Automatización e IA',
  Macros: 'Automatización e IA',
  Conocimiento: 'Automatización e IA',
  'Asistente y modelos': 'Automatización e IA',
  Catálogo: 'Ventas',
  Campañas: 'Ventas',
  'Bajas y altas': 'Ventas',
  'Etapas del embudo': 'Ventas',
};

/**
 * Opens a page from the menu (spec 0087): the section's entry on the rail opens its panel, where
 * the page is. `rail` is the name of that entry in the page's language; by default, the section
 * the page is in.
 */
export async function openSettings(page: Page, entry: string, rail = SECTION_OF[entry] ?? 'Ajustes') {
  const nav = page.getByRole('navigation', { name: /^(Principal|Main)$/ });
  await nav.getByRole('link', { name: rail, exact: true }).click();
  await nav.getByRole('link', { name: entry, exact: true }).click();
}

export const AGENT_PASSWORD = 'e2e-password-agent';

/** The admin invites an agent by email and the agent creates the account from the link. */
export async function newAgent(admin: Page, browser: Browser) {
  const email = uniqueEmail('agent-inbox');
  const agentName = `Zoe ${Date.now()}`;
  await openSettings(admin, 'Miembros');
  await admin.getByLabel('Email').fill(email);
  await admin.getByRole('combobox', { name: 'Rol', exact: true }).click();
  await admin.getByRole('option', { name: 'Agente' }).click();
  await admin.getByRole('button', { name: 'Invitar' }).click();
  await expect(admin.getByRole('button', { name: `Revocar la invitación de ${email}` })).toBeVisible();

  const context = await browser.newContext({ locale: 'es-ES' });
  const page = await context.newPage();
  await page.goto(await linkFromEmail(admin, email, '/invite'));
  await page.getByLabel('Tu nombre').fill(agentName);
  await page.getByLabel('Contraseña').fill(AGENT_PASSWORD);
  await page.getByRole('button', { name: 'Crear cuenta y aceptar' }).click();
  // To the login, with the email filled in.
  await expect(page.getByRole('heading', { name: 'Iniciar sesión' })).toBeVisible();
  await page.getByLabel('Contraseña', { exact: true }).fill(AGENT_PASSWORD);
  await page.getByRole('button', { name: 'Entrar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  return { page, context, email, name: agentName };
}

/**
 * On an inbox's page: turns off automatic assignment (spec 0027), so a conversation stays without
 * an owner until someone takes it. New inboxes hand out conversations by themselves, and the
 * development user is connected in every journey.
 */
export async function turnOffAutoAssign(page: Page) {
  await page.getByRole('tab', { name: 'Asignación' }).click();
  const toggle = page.getByRole('checkbox', { name: 'Asignar conversaciones automáticamente' });
  await toggle.uncheck();
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Cambios guardados.')).toBeVisible();
}
