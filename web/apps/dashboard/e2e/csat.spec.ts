import { createServer, type Server } from 'node:http';

import { expect, type Frame, type Page, test } from '@playwright/test';

import { login, turnOffAutoAssign, useDemoCompany } from './helpers';

// Journey of spec 0042 against the real backend: an admin turns the satisfaction survey on for a
// web chat inbox, the agent answers and resolves, the visitor gets the link in the chat and rates
// the conversation, and the panel and the reports show the rating.

const SITE_PORT = 4598;
const SITE = `http://127.0.0.1:${SITE_PORT}`;

function serveSite(installCode: string): Promise<Server> {
  const html = `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>Tienda</title></head><body><h1>Tienda</h1>${installCode}</body></html>`;
  const server = createServer((_req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(html);
  });
  return new Promise((resolve) => server.listen(SITE_PORT, '127.0.0.1', () => resolve(server)));
}

async function widgetFrame(site: Page): Promise<Frame> {
  await expect.poll(() => site.frames().some((f) => f.url().includes('/widget/frame'))).toBe(true);
  const frame = site.frames().find((f) => f.url().includes('/widget/frame'));
  if (!frame) throw new Error('no widget frame');
  return frame;
}

test('a visitor rates a resolved conversation from the survey link and the panel shows it', async ({
  page,
  browser,
}) => {
  const stamp = Date.now();
  const name = `Encuesta ${stamp}`;
  let conversationUrl = '';

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.goto('/settings/inboxes/new');
  await page.getByRole('radio', { name: 'Chat web' }).check();
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Dirección del sitio').fill(SITE);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(name);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('checkbox', { name: /dev@omni\.local/ }).check();
  await page.getByRole('button', { name: 'Crear bandeja' }).click();
  await expect(page.getByRole('heading', { name })).toBeVisible();
  await turnOffAutoAssign(page);

  // The survey: on, with its own text.
  await page.getByRole('tab', { name: 'Encuesta' }).click();
  await page.getByRole('checkbox', { name: 'Enviar la encuesta al resolver' }).click();
  await page.getByLabel('Texto de la encuesta').fill(`¿Qué tal te atendimos? ${stamp}`);
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Encuesta guardada.')).toBeVisible();

  await page.getByRole('tab', { name: 'Instalación' }).click();
  const installCode = await page.getByRole('textbox', { name: 'Código del widget' }).inputValue();

  const server = await serveSite(installCode);
  const visitorContext = await browser.newContext({ locale: 'es-ES' });
  try {
    const site = await visitorContext.newPage();
    await site.goto(SITE);
    const frame = await widgetFrame(site);
    await site.evaluate(() => (window as unknown as { Omni: { open(): void } }).Omni.open());
    await frame.getByRole('button', { name: 'Empezar conversación' }).click();
    const composer = frame.getByRole('textbox', { name: 'Escribe un mensaje…' });
    await composer.fill(`Hola, necesito ayuda ${stamp}`);
    await composer.press('Enter');
    const visitorLog = frame.getByRole('log', { name: 'Mensajes' });

    // The agent answers and resolves: the survey goes to the chat with its link.
    await page.goto('/');
    await page
      .getByRole('link')
      .filter({ hasText: `Hola, necesito ayuda ${stamp}` })
      .first()
      .click();
    const thread = page.getByRole('log');
    await expect(thread.getByText(`Hola, necesito ayuda ${stamp}`)).toBeVisible();
    conversationUrl = page.url();
    await page.getByRole('button', { name: 'Tomar y responder' }).click();
    await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(`Listo, resuelto ${stamp}`);
    await page.getByRole('button', { name: 'Enviar', exact: true }).click();
    await expect(visitorLog.getByText(`Listo, resuelto ${stamp}`)).toBeVisible();
    await page.locator('header').getByRole('button', { name: 'Resolver' }).click();

    const survey = visitorLog.getByText(new RegExp(`¿Qué tal te atendimos\\? ${stamp}`));
    await expect(survey).toBeVisible({ timeout: 20_000 });
    const text = (await visitorLog.textContent()) ?? '';
    const link = text.match(/https?:\/\/\S+\/survey\/[A-Za-z0-9_-]{64}/)?.[0];
    expect(link).toBeTruthy();

    // The visitor opens the link and rates it.
    const rate = await visitorContext.newPage();
    await rate.goto(link as string);
    const faces = rate.getByRole('group', { name: /¿Cómo te atendió/ });
    await faces.getByText('Excelente').click();
    await rate.getByLabel('Cuéntanos más (opcional)').fill(`Muy amables ${stamp}`);
    await rate.getByRole('button', { name: 'Enviar' }).click();
    await expect(rate.getByRole('heading', { name: '¡Gracias por tu respuesta!' })).toBeVisible();
  } finally {
    await visitorContext.close();
    await new Promise((resolve) => server.close(resolve));
  }

  // The thread and the panel show the rating; the reports list the answer.
  await page.goto(conversationUrl);
  await expect(page.getByRole('log').getByText('Se envió la encuesta de satisfacción')).toBeVisible();
  await expect(page.getByRole('log').getByText('El cliente calificó 5 de 5')).toBeVisible();
  await expect(page.getByText('5 de 5 · Excelente')).toBeVisible();
  await page.goto('/reports?tab=csat');
  await expect(page.getByRole('tab', { name: 'Satisfacción', selected: true })).toBeVisible();
  await expect(page.getByText(`Muy amables ${stamp}`)).toBeVisible();

  // Leave nothing behind for the next run.
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});
