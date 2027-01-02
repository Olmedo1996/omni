import { createServer, type Server } from 'node:http';

import { expect, type Frame, type Page, test } from '@playwright/test';

import { signInToOwnCompany, turnOffAutoAssign, uniqueEmail } from './helpers';

// Journey of specs 0040 and 0041 (copilot) against the real backend and the fake AI provider of cmd/fakeai
// (make ai-fake), which answers like OpenAI. The backend runs with AI_ALLOW_PRIVATE_NETWORK=true.
// A visitor of a small site starts a web chat so the agent has a conversation to work on.
// Without the fake the journey is skipped.

const AI = process.env.FAKE_AI_URL || 'http://127.0.0.1:9095';
const KEY = 'sk-fake-omni-0000000000000000';
const SITE_PORT = 4598;
const SITE = `http://127.0.0.1:${SITE_PORT}`;

function serveSite(installCode: string): Promise<Server> {
  const html = `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>Tienda</title></head><body><h1>Tienda IA</h1>${installCode}</body></html>`;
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

async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label }).click();
  await page.getByRole('option', { name: option }).click();
}

test('an admin connects an AI provider, and an agent rewrites a draft, summarizes, asks the copilot and sees the cost', async ({
  page,
  browser,
}) => {
  // A long journey (a new account, the AI settings, a web chat and three AI answers) that runs
  // first in its worker, while Vite still compiles the pages it opens: 30 seconds fall short.
  test.setTimeout(60_000);
  const up = await page.request.get(`${AI}/_fake/calls`).catch(() => null);
  test.skip(!up?.ok(), 'the fake AI provider is not running (make ai-fake)');
  await page.request.post(`${AI}/_fake/fail`, { data: {} });

  const stamp = Date.now();
  const provider = `IA falsa ${stamp}`;
  const model = `fake-chat-${stamp}`;
  const inbox = `Chat IA ${stamp}`;
  const visitor = `Marta ${stamp}`;

  // Its own company: the assistant journey changes the AI settings of a company too.
  const admin = await signInToOwnCompany(page, `Iris ${stamp}`, 'e2e-password-ai');

  // Settings → IA: a provider whose key is never shown again, tested against the fake.
  await page.goto('/automation/ai');
  await expect(page.getByRole('heading', { name: 'IA', level: 1 })).toBeVisible();
  await page.getByRole('button', { name: 'Agregar proveedor' }).click();
  const form = page.getByRole('dialog', { name: 'Agregar proveedor' });
  await choose(page, 'Proveedor', 'Compatible con OpenAI');
  await form.getByLabel('Nombre').fill(provider);
  await form.getByLabel('Dirección (URL base)').fill(`${AI}/v1`);
  await form.getByLabel('Clave de API').fill(KEY);
  await form.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Proveedor agregado.')).toBeVisible();
  const row = page.getByRole('row', { name: new RegExp(provider) });
  await expect(row.getByText(`…${KEY.slice(-4)}`)).toBeVisible();
  await row.getByRole('button', { name: 'Probar' }).click();
  await expect(page.getByText(/^Funciona: ofrece/)).toBeVisible();

  // A model with its prices, picked for rewriting and summaries.
  await page.getByRole('tab', { name: 'Modelos' }).click();
  await page.getByRole('button', { name: 'Agregar modelo' }).click();
  const modelForm = page.getByRole('dialog', { name: 'Agregar modelo' });
  await choose(page, 'Proveedor', provider);
  await modelForm.getByLabel('Modelo').fill(model);
  await modelForm.getByLabel('Entrada (USD por millón de tokens)').fill('1000');
  await modelForm.getByLabel('Salida (USD por millón de tokens)').fill('2000');
  await modelForm.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Modelo agregado.')).toBeVisible();

  await page.getByRole('tab', { name: 'Funciones y límites' }).click();
  await choose(page, 'Reescribir borradores', `${model} · ${provider}`);
  await choose(page, 'Resumir conversaciones', `${model} · ${provider}`);
  await choose(page, 'Copiloto', `${model} · ${provider}`);
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Cambios guardados.')).toBeVisible();

  // A web chat inbox, and a visitor who writes from the site.
  await page.goto('/settings/inboxes/new');
  await page.getByRole('radio', { name: 'Chat web' }).check();
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Dirección del sitio').fill(SITE);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(inbox);
  await page.getByRole('button', { name: 'Siguiente' }).click();
  await page.getByRole('checkbox', { name: new RegExp(admin.replaceAll('.', '\\.')) }).check();
  await page.getByRole('button', { name: 'Crear bandeja' }).click();
  await expect(page.getByRole('heading', { name: inbox })).toBeVisible();
  await turnOffAutoAssign(page);
  // The visitor gives a name before the chat: a contact without one would show as "Sin
  // nombre" to the other journeys of the demo company.
  await page.getByRole('tab', { name: 'Formulario previo' }).click();
  await page.getByRole('checkbox', { name: 'Pedir datos antes de empezar' }).check();
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Cambios guardados.')).toBeVisible();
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
    await frame.getByLabel(/^Nombre/).fill(visitor);
    await frame.getByLabel(/^Email/).fill(uniqueEmail('visitante-ia'));
    await frame.getByRole('button', { name: 'Empezar conversación' }).click();
    const box = frame.getByRole('textbox', { name: 'Escribe un mensaje…' });
    await box.fill('Hola, ¿llega mi pedido?');
    await box.press('Enter');
    await expect(frame.getByRole('log', { name: 'Mensajes' }).getByText('¿llega mi pedido?')).toBeVisible();

    // The agent rewrites a draft: the proposal waits until it is taken, nothing is sent.
    await page.goto('/');
    await page.getByRole('link').filter({ hasText: visitor }).first().click();
    await page.getByRole('button', { name: 'Tomar y responder' }).click();
    const composer = page.getByRole('textbox', { name: 'Escribe tu respuesta' });
    await composer.fill('ya sale hoy');
    await page.getByRole('button', { name: 'IA', exact: true }).click();
    await page.getByRole('menuitem', { name: 'Más amable' }).click();
    await expect(page.getByTestId('ai-proposal')).toContainText('Rewritten:');
    await page.getByRole('button', { name: 'Reemplazar' }).click();
    await expect(composer).toHaveValue(/^Rewritten:/);

    // The summary is saved as a private note.
    await page.getByRole('button', { name: 'Resumir', exact: true }).click();
    const summary = page.getByRole('dialog', { name: 'Resumen de la conversación' });
    await expect(summary.getByText(/^Summary: \d+ lines$/)).toBeVisible();
    await summary.getByRole('button', { name: 'Guardar como nota' }).click();
    await expect(page.getByText('Guardado como nota.')).toBeVisible();
    // The dialog hides the rest of the page from the accessibility tree until it closes.
    await summary.getByRole('button', { name: 'Cerrar' }).first().click();
    await expect(summary).toBeHidden();
    // The note's text shares its bubble with the «Nota interna» label.
    await expect(page.getByRole('log').getByText(/Summary: \d+ lines/)).toBeVisible();

    // The copilot of the panel (spec 0041): a starter, then «Usar» proposes the answer in the
    // composer, which still sends nothing by itself.
    const copilot = page.getByRole('region', { name: 'Copiloto' });
    await copilot.getByRole('button', { name: 'Sugerir respuesta' }).click();
    const answer = copilot.getByTestId('copilot-answer');
    await expect(answer).toContainText('Copilot: Sugiere una respuesta para el cliente.');
    await answer.getByRole('button', { name: 'Usar' }).click();
    await expect(page.getByTestId('ai-proposal')).toContainText('Copilot:');
    await page.getByRole('button', { name: 'Reemplazar' }).click();
    await expect(composer).toHaveValue(/^Copilot:/);
    await copilot.getByRole('button', { name: 'Nuevo chat' }).click();
    await expect(copilot.getByText('Pregúntale sobre esta conversación o la base de conocimiento.')).toBeVisible();
  } finally {
    await visitorContext.close();
    await new Promise((resolve) => server.close(resolve));
  }

  // Usage: the two calls, with a cost from the prices above.
  await page.goto('/automation/ai');
  await page.getByRole('tab', { name: 'Uso' }).click();
  await page.getByRole('tab', { name: 'Función' }).click();
  await expect(page.getByRole('row', { name: /Reescribir/ })).toBeVisible();
  await expect(page.getByRole('row', { name: /Resumir/ })).toBeVisible();
  await expect(page.getByRole('row', { name: /Copiloto/ })).toBeVisible();
  await expect(page.getByTestId('ai-usage-total')).not.toHaveText(/US\$\s?0,00\b|0,00\s?US\$/);
});
