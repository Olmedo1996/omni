import { expect, type Page, test } from '@playwright/test';

import { login, turnOffAutoAssign, useDemoCompany } from './helpers';

// Journey of spec 0035 against the real backend and the fake mail server of cmd/fakeemail
// (make email-fake). The backend runs with EMAIL_ALLOW_PRIVATE_NETWORK=true and reads each
// mailbox every EMAIL_POLL_INTERVAL. Without the fake the journey is skipped.
// The journeys of spec 0044 (Google) live here too: the fake has one mailbox, and two files
// run at the same time, so each would archive the other's inbox. One file runs them in turn.

const MAIL = process.env.FAKE_EMAIL_URL || 'http://127.0.0.1:9096';
const ADDRESS = 'soporte@empresa.test';
const PASSWORD = 'clave-dev';
// One poll interval (15 s in the E2E run) plus processing.
const READ = { timeout: 45_000 };

interface Sent {
  to: string[];
  raw: string;
}

async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label }).click();
  await page.getByRole('option', { name: option }).click();
}

test('an admin connects a mailbox, and an agent answers a mail with CC in the same thread', async ({ page }) => {
  const up = await page.request.get(`${MAIL}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake mail server is not running (make email-fake)');

  const stamp = Date.now();
  const name = `Correo ${stamp}`;
  const customer = `ana${stamp}@cliente.test`;
  const subject = `Pedido ${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // The fake mailbox may still be in an inbox of an earlier run: archive that one and try again.
  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'Correo' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await choose(page, 'Proveedor de correo', 'Otro servidor');
    await page.getByLabel('Dirección de correo').fill(ADDRESS);
    await page.getByLabel('Contraseña', { exact: true }).fill(PASSWORD);
    await page.getByLabel('Servidor de entrada (IMAP)').fill('127.0.0.1');
    await page.getByLabel('Puerto IMAP').fill('1143');
    await choose(page, 'Seguridad IMAP', 'Sin cifrar (solo pruebas)');
    await page.getByLabel('Servidor de salida (SMTP)').fill('127.0.0.1');
    await page.getByLabel('Puerto SMTP').fill('2525');
    await choose(page, 'Seguridad SMTP', 'Sin cifrar (solo pruebas)');
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Nombre', { exact: true }).fill(name);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByRole('checkbox', { name: /dev@omni\.local/ }).check();
    await page.getByRole('button', { name: 'Crear bandeja' }).click();
  };
  await create();
  const taken = page.getByRole('link', { name: 'Ver la bandeja que la tiene' });
  await expect(page.getByRole('heading', { name }).or(taken)).toBeVisible();
  if (await taken.isVisible()) {
    await taken.click();
    await page.getByRole('button', { name: 'Archivar bandeja' }).click();
    await page.getByRole('button', { name: 'Sí, archivar' }).click();
    await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
    await create();
    await expect(page.getByRole('heading', { name })).toBeVisible();
  }
  await turnOffAutoAssign(page);

  // The mailbox needs no webhook: the connection tab shows none.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText(ADDRESS)).toBeVisible();
  await expect(page.getByText('URL del webhook', { exact: true })).toHaveCount(0);
  await expect(page.getByText(/contraseña del buzón/)).toBeVisible();

  // A customer writes, with a copy to a colleague and a tracking image.
  const inbound = await page.request.post(`${MAIL}/_fake/inbound`, {
    data: {
      from: customer,
      name: `Ana ${stamp}`,
      subject,
      cc: ['jefe@cliente.test'],
      text: '¿Dónde está mi pedido?',
      html: '<p>¿Dónde está <b>mi pedido</b>?</p><img src="https://tracker.e2e.test/p.gif">',
      message_id: `m-${stamp}@cliente.test`,
    },
  });
  expect(inbound.ok()).toBe(true);

  await page.goto('/');
  const row = page
    .getByRole('link')
    .filter({ hasText: `Ana ${stamp}` })
    .first();
  await expect(async () => {
    await page.reload();
    await expect(row).toBeVisible({ timeout: 2_000 });
  }).toPass(READ);
  await row.click();
  const thread = page.getByRole('log');
  await expect(thread.getByText(subject)).toBeVisible();
  await expect(thread.getByText('¿Dónde está mi pedido?')).toBeVisible();
  await expect(thread.getByText('CC: jefe@cliente.test')).toBeVisible();

  // The original opens in a sandboxed frame, with remote images blocked until asked.
  await thread.getByRole('button', { name: 'Ver correo original' }).click();
  const frame = page.getByTestId('email-original');
  await expect(frame).toHaveAttribute('sandbox', 'allow-popups allow-popups-to-escape-sandbox');
  await expect(
    page.frameLocator('[data-testid="email-original"]').getByText('mi pedido', { exact: true }),
  ).toBeVisible();
  await expect(page.getByRole('button', { name: 'Cargar imágenes' })).toBeVisible();

  // The reply keeps the colleague in CC and adds a hidden copy.
  await page.getByRole('button', { name: 'Tomar y responder' }).click();
  const fields = page.getByTestId('email-reply-fields');
  await expect(fields.getByText('jefe@cliente.test')).toBeVisible();
  await expect(fields.getByLabel('Asunto')).toHaveValue(`Re: ${subject}`);
  await fields.getByRole('button', { name: 'Añadir CCO' }).click();
  await fields.getByLabel('CCO').fill('ventas@empresa.test');
  await fields.getByLabel('CCO').press('Enter');
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(`Sale el lunes. ${stamp}`);
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();

  await expect
    .poll(
      async () => {
        const sent = (await (await page.request.get(`${MAIL}/_fake/sent`)).json()) as Sent[];
        const mail = sent.find((s) => s.raw.includes(`Sale el lunes. ${stamp}`));
        if (!mail) return 'not sent';
        const ok =
          mail.to.includes(customer) &&
          mail.to.includes('jefe@cliente.test') &&
          mail.to.includes('ventas@empresa.test') &&
          mail.raw.includes(`In-Reply-To: <m-${stamp}@cliente.test>`) &&
          mail.raw.includes(`Subject: Re: ${subject}`) &&
          !/^Bcc:/im.test(mail.raw); // a hidden copy never shows in the headers
        return ok ? 'threaded' : 'wrong headers';
      },
      { timeout: 20_000 },
    )
    .toBe('threaded');

  // Leave the fake mailbox free for the next run.
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});

// Journey of spec 0044 with the fake Google of cmd/fakeemail (EMAIL_OAUTH_DEV_URL pointing at it).
async function archiveOpenInbox(page: Page) {
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
}

test('an admin connects a mailbox with Google and reads its mail without a password', async ({ page }) => {
  const up = await page.request.get(`${MAIL}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake mail server is not running (make email-fake)');
  // The first read of a new mailbox waits for the next poll (15 s in the E2E run).
  test.setTimeout(120_000);

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const connect = async () => {
    await page.goto('/settings/inboxes/new?channel=email');
    await page.getByRole('button', { name: 'Conectar con Google' }).click();
    await expect(page.getByRole('heading', { name: 'Google falso' })).toBeVisible();
    await page.getByRole('link', { name: 'Permitir' }).click();
  };
  await connect();
  const done = page.getByText('Buzón conectado. Omni empieza a leerlo en menos de un minuto.');
  const taken = page.getByText('Esa dirección ya tiene una bandeja. Ábrela y usa Volver a conectar.');
  await expect(done.or(taken)).toBeVisible();
  if (await taken.isVisible()) {
    // An earlier run left the fake mailbox in an inbox: archive it and connect again.
    await archiveOpenInbox(page);
    await connect();
    await expect(done).toBeVisible();
  }
  await expect(page.getByRole('heading', { name: ADDRESS })).toBeVisible();

  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText('Conectada con Google')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Volver a conectar con Google' })).toBeVisible();
  await expect(page.getByText('Actualizar credenciales')).toHaveCount(0);

  // A customer writes: omni reads it with the token.
  const stamp = Date.now();
  const subject = `OAuth ${stamp}`;
  const inbound = await page.request.post(`${MAIL}/_fake/inbound`, {
    data: { from: `oauth${stamp}@cliente.test`, subject, text: `Hola por OAuth ${stamp}` },
  });
  expect(inbound.ok()).toBeTruthy();
  await page.goto('/');
  const row = page
    .getByRole('link')
    .filter({ hasText: `oauth${stamp}` })
    .first();
  await expect(async () => {
    await page.reload();
    await expect(row).toBeVisible({ timeout: 2_000 });
  }).toPass(READ);
  await row.click();
  await expect(page.getByRole('log').getByText(`Hola por OAuth ${stamp}`)).toBeVisible();

  // Leave the address free for the password journey (spec 0035).
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${ADDRESS}` }).click();
  await archiveOpenInbox(page);
});
