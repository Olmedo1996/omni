import { createServer, type Server } from 'node:http';

import { expect, type Frame, type Page, test } from '@playwright/test';

import { login, turnOffAutoAssign, uniqueEmail, useDemoCompany } from './helpers';

// Journey of spec 0028 against the real backend and the widget's dev server (Vite on :5174,
// which Playwright starts too). A small page on another origin plays the customer's site: it
// has only the code of the Installation tab, as a real site would.

const SITE_PORT = 4599;
const SITE = `http://127.0.0.1:${SITE_PORT}`;

// A 1x1 picture and the smallest PDF the backend recognises as one, for spec 0029.
const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==',
  'base64',
);
const PDF = Buffer.from('%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n');

/** Serves one page with the install code at SITE, until close(). */
function serveSite(installCode: string): Promise<Server> {
  const html = `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>Tienda</title></head><body><h1>Tienda de prueba</h1>${installCode}</body></html>`;
  const server = createServer((_req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(html);
  });
  return new Promise((resolve) => server.listen(SITE_PORT, '127.0.0.1', () => resolve(server)));
}

/** The widget's iframe, inside the closed shadow root the script adds to the site. */
async function widgetFrame(site: Page): Promise<Frame> {
  await expect.poll(() => site.frames().some((f) => f.url().includes('/widget/frame'))).toBe(true);
  const frame = site.frames().find((f) => f.url().includes('/widget/frame'));
  if (!frame) throw new Error('no widget frame');
  return frame;
}

test('an admin installs the web chat, talks with a visitor of the site, they exchange files and options', async ({
  page,
  browser,
}) => {
  const stamp = Date.now();
  const name = `Chat web ${stamp}`;
  const visitor = `Lucía ${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // Only the site's address is asked for: the key and the identity secret are made by omni.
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

  // The form before the chat asks for the name and the email (the defaults of each field).
  await page.getByRole('tab', { name: 'Formulario previo' }).click();
  await page.getByRole('checkbox', { name: 'Pedir datos antes de empezar' }).check();
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Cambios guardados.')).toBeVisible();

  await page.getByRole('tab', { name: 'Instalación' }).click();
  const installCode = await page.getByRole('textbox', { name: 'Código del widget' }).inputValue();
  expect(installCode).toContain('/widget/sdk.js');

  const server = await serveSite(installCode);
  const visitorContext = await browser.newContext({ locale: 'es-ES' });
  try {
    // The visitor opens the site, then the chat, and fills in the form.
    const site = await visitorContext.newPage();
    await site.goto(`${SITE}/precios`);
    const frame = await widgetFrame(site);
    await site.evaluate(() => (window as unknown as { Omni: { open(): void } }).Omni.open());
    await frame.getByRole('button', { name: 'Empezar conversación' }).click();
    await frame.getByLabel(/^Nombre/).fill(visitor);
    await frame.getByLabel(/^Email/).fill(uniqueEmail('visitante'));
    await frame.getByRole('button', { name: 'Empezar conversación' }).click();
    const composer = frame.getByRole('textbox', { name: 'Escribe un mensaje…' });
    await composer.fill('Hola, ¿hacen envíos?');
    await composer.press('Enter');
    const visitorLog = frame.getByRole('log', { name: 'Mensajes' });
    await expect(visitorLog.getByText('Hola, ¿hacen envíos?')).toBeVisible();

    // The agent finds it in the inbox, with the page the visitor is on.
    await page.goto('/');
    await page.getByRole('link').filter({ hasText: visitor }).first().click();
    const thread = page.getByRole('log');
    await expect(thread.getByText('Hola, ¿hacen envíos?')).toBeVisible();
    await expect(page.getByRole('region', { name: 'Información' }).getByText(`${SITE}/precios`)).toBeVisible();
    await page.getByRole('button', { name: 'Tomar y responder' }).click();

    // The agent sees the visitor writing, without the text.
    await composer.pressSequentially('Y a Córdoba');
    await expect(page.getByText('El visitante está escribiendo…')).toBeVisible();
    await expect(page.getByText('Y a Córdoba')).toHaveCount(0);

    // The answer reaches the visitor at once.
    await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(`Sí, a todo el país ${stamp}`);
    await page.getByRole('button', { name: 'Enviar', exact: true }).click();
    await expect(visitorLog.getByText(`Sí, a todo el país ${stamp}`)).toBeVisible();

    // Reactions both ways (spec 0045): the visitor reacts to the answer, the agent to the question.
    const answer = visitorLog.getByRole('listitem').filter({ hasText: `Sí, a todo el país ${stamp}` });
    await answer.getByRole('button', { name: 'Reaccionar al mensaje' }).click();
    await answer.getByRole('button', { name: 'Reaccionar con ❤️' }).click();
    await expect(answer.getByRole('button', { name: '❤️: tu reacción' })).toBeVisible();
    const bubble = (text: string) => thread.locator('[class~="group/msg"]').filter({ hasText: text });
    await expect(bubble(`Sí, a todo el país ${stamp}`).getByRole('button', { name: '❤️: El contacto' })).toBeVisible();
    const question = bubble('Hola, ¿hacen envíos?');
    await question.hover();
    await question.getByRole('button', { name: 'Reaccionar', exact: true }).click();
    await question.getByRole('button', { name: 'Reaccionar con 👍' }).click();
    await expect(
      visitorLog
        .getByRole('listitem')
        .filter({ hasText: 'Hola, ¿hacen envíos?' })
        .getByRole('img', { name: '👍: reacción del equipo' }),
    ).toBeVisible();

    // Files both ways (spec 0029): the agent sends a picture without text and the visitor sees it.
    const picture = `foto-${stamp}.png`;
    await page.locator('input[type="file"]').setInputFiles({ name: picture, mimeType: 'image/png', buffer: PNG });
    await expect(page.getByRole('button', { name: `Quitar ${picture}` })).toBeVisible();
    await page.getByRole('button', { name: 'Enviar', exact: true }).click();
    await expect(thread.getByRole('button', { name: `Ver ${picture} en grande` })).toBeVisible();
    const seen = visitorLog.getByRole('img', { name: picture });
    await expect(seen).toBeVisible();
    await expect(seen).toHaveAttribute('src', /^blob:/);

    // The visitor sends a PDF with the clip and the agent downloads it.
    const pdf = `pedido-${stamp}.pdf`;
    await frame.locator('input[type="file"]').setInputFiles({ name: pdf, mimeType: 'application/pdf', buffer: PDF });
    await frame.getByRole('button', { name: 'Enviar' }).click();
    await expect(visitorLog.getByRole('button', { name: `Descargar ${pdf}` })).toBeVisible();
    const link = thread.getByRole('link', { name: `Descargar ${pdf}` });
    await expect(link).toBeVisible();
    const download = page.waitForEvent('download');
    await link.click();
    expect((await download).suggestedFilename()).toBe(pdf);

    // Options (spec 0062): the agent offers two choices, the visitor taps one and the agent sees it.
    const ask = `¿Qué necesitas? ${stamp}`;
    await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(ask);
    await page.getByRole('button', { name: 'Opciones', exact: true }).click();
    await page.getByLabel('Opción 1', { exact: true }).fill('Envíos');
    await page.getByLabel('Opción 2', { exact: true }).fill('Pagos');
    await expect(page.getByTestId('options-look')).toHaveText('El cliente verá botones.');
    await page.getByRole('button', { name: 'Enviar', exact: true }).click();
    await expect(bubble(ask).getByText('Opciones enviadas')).toBeVisible();
    const offered = visitorLog.getByRole('listitem').filter({ hasText: ask });
    await offered.getByRole('button', { name: 'Pagos' }).click();
    await expect(offered.getByRole('button', { name: 'Pagos' })).toHaveAttribute('aria-pressed', 'true');
    await expect(thread.getByTestId('chosen-option').filter({ hasText: 'Eligió: Pagos' })).toBeVisible();
    await expect(bubble(ask).getByLabel('Elegida')).toBeVisible();
  } finally {
    await visitorContext.close();
    await new Promise((resolve) => server.close(resolve));
  }

  // Leave nothing behind for the next run.
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});
