import { expect, test } from '@playwright/test';

import { login, newAgent, turnOffAutoAssign, useDemoCompany, userMenu } from './helpers';

// Journey of spec 0020 against the real backend and the fake Meta of cmd/fakemeta
// (make whatsapp-fake). The backend runs with WHATSAPP_ENABLED=true and
// WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099. Without the fake the journey is skipped.

const META = process.env.FAKE_META_URL || 'http://127.0.0.1:9099';
const TOKEN = 'EAAdevfakemetaaccesstoken0001';
const NEW_TOKEN = `EAAe2enewtoken${Date.now()}`;
const APP_SECRET = 'devfakemetaappsecret0001';

test('an admin connects WhatsApp, answers a contact, sends a template and replaces a rejected token', async ({
  page,
}) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp ${stamp}`;
  const contact = `Beto ${stamp}`;
  const from = `549115${String(stamp).slice(-7)}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // Create the inbox with the values the fake prints. The fake number may still be in an inbox
  // of an earlier run: archive that one and try again.
  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Nombre', { exact: true }).fill(name);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    // Only members of the inbox can take its conversations.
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
  // The conversation is taken by hand below, so nobody may receive it automatically first.
  await turnOffAutoAssign(page);

  // Connection: the number Meta reported, the webhook URL and its verify token.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText('+1 555 010 0001')).toBeVisible();
  await expect(page.getByText('Omni Dev')).toBeVisible();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  const verify = await page.getByRole('textbox', { name: 'Token de verificación' }).inputValue();
  expect(webhook).toContain(`/webhooks/whatsapp/${verify}`);

  // Meta's handshake, then the contact writes.
  const challenge = await page.request.get(webhook, {
    params: { 'hub.mode': 'subscribe', 'hub.verify_token': verify, 'hub.challenge': '4242' },
  });
  expect(await challenge.text()).toBe('4242');
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);
  const inbound = await page.request.post(`${META}/_fake/inbound`, {
    data: { from, name: contact, text: 'Hola, ¿tienen stock?' },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);

  // The agent answers inside the 24-hour window.
  await page.goto('/');
  await page.getByRole('link').filter({ hasText: contact }).first().click();
  const thread = page.getByRole('log');
  await expect(thread.getByText('Hola, ¿tienen stock?')).toBeVisible();
  await page.getByRole('button', { name: 'Tomar y responder' }).click();
  await expect(page.getByText(/^Ventana de 24 h abierta hasta/)).toBeVisible();
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill(`Sí, ¿qué modelo? ${stamp}`);
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect
    .poll(async () => {
      const sent = (await (await page.request.get(`${META}/_fake/sent`)).json()) as { Text: string }[];
      return sent.some((s) => s.Text === `Sí, ¿qué modelo? ${stamp}`);
    })
    .toBe(true);

  // Spec 0039: a reply with formatting reaches WhatsApp with its own marks and real line breaks.
  const box = page.getByRole('textbox', { name: 'Escribe tu respuesta' });
  await box.fill(`Pedido ${stamp} listo`);
  await box.evaluate((el: HTMLTextAreaElement) => el.setSelectionRange(0, 6));
  await box.press('Control+b');
  await expect(box).toHaveValue(`**Pedido** ${stamp} listo`);
  await box.press('End');
  await box.pressSequentially('\n- uno\n- dos');
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect
    .poll(async () => {
      const sent = (await (await page.request.get(`${META}/_fake/sent`)).json()) as { Text: string }[];
      return sent.some((s) => s.Text.startsWith(`*Pedido* ${stamp} listo\n`) && s.Text.includes('- uno\n- dos'));
    })
    .toBe(true);
  await expect(thread.locator('strong').filter({ hasText: 'Pedido' })).toBeVisible();

  // The draft stays when the agent leaves the conversation, even after a reload.
  await box.fill(`Borrador ${stamp}`);
  await page.goto('/');
  await page.getByRole('link').filter({ hasText: contact }).first().click();
  await expect(page.getByRole('textbox', { name: 'Escribe tu respuesta' })).toHaveValue(`Borrador ${stamp}`);
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill('');

  // An approved template, with its variables and preview.
  await page.getByRole('button', { name: 'Plantilla', exact: true }).click();
  await page.getByRole('button', { name: /order_ready/ }).click();
  await page.getByLabel('Valor de {{1}}').fill('Beto');
  await page.getByLabel('Valor de {{2}}').fill(`A-${stamp}`);
  await expect(page.getByTestId('template-preview')).toHaveText(`Hola Beto, tu pedido A-${stamp} está listo.`);
  await page.getByRole('button', { name: 'Enviar plantilla' }).click();
  await expect(thread.getByText(`Hola Beto, tu pedido A-${stamp} está listo.`)).toBeVisible();
  await expect(thread.getByText('Plantilla order_ready')).toBeVisible();

  // Meta stops accepting the token: the next message fails and the inbox says so.
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: false } });
  await page.getByRole('textbox', { name: 'Escribe tu respuesta' }).fill('¿Seguís ahí?');
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect(thread.getByText('No se pudo entregar')).toBeVisible({ timeout: 15_000 });
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('tab', { name: 'Conexión' }).click();
  await expect(page.getByText(/El canal rechazó el token al enviar/)).toBeVisible();

  // A new token of the same account fixes it; the webhook URL stays.
  await page.request.post(`${META}/_fake/token`, { data: { token: NEW_TOKEN, ok: true } });
  const form = page.getByRole('form', { name: 'Actualizar credenciales' });
  await form.getByLabel('Token de acceso').fill(NEW_TOKEN);
  await form.getByLabel('Clave secreta de la app').fill(APP_SECRET);
  await form.getByRole('button', { name: 'Guardar credenciales' }).click();
  await expect(page.getByText(/Credenciales actualizadas/)).toBeVisible();
  await expect(page.getByText(/El canal rechazó el token al enviar/)).toHaveCount(0);
  await expect(page.getByRole('textbox', { name: 'URL del webhook' })).toHaveValue(webhook);
  await expect(page.getByText(NEW_TOKEN)).toHaveCount(0);

  // Leave the fake number free for the next run.
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});

// Spec 0024 runs here, after the journey above and in the same worker, because it needs a
// conversation and the fake Meta has one number: two files using it at once would take it from
// each other.
test('an admin writes a shared reply and a macro, inserts the reply with / and applies the macro', async ({ page }) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp replies ${stamp}`;
  const contact = `Carla Paz ${stamp}`;
  const from = `549116${String(stamp).slice(-7)}`;
  const shortcut = `envio${String(stamp).slice(-6)}`;
  const macro = `Cerrar envío ${stamp}`;
  const tag = `e2e-${String(stamp).slice(-6)}`;
  // The macro resolves the conversation. Stay on it to check what the macro did, instead of
  // opening the next one (spec 0026, on by default and stored in the browser).
  await page.addInitScript(() => {
    try {
      localStorage.setItem('omni.nextOnResolve', 'off');
    } catch {
      // about:blank has no storage; the app's own pages do.
    }
  });

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // A shared reply with a variable, from Settings → Replies.
  await page.goto('/settings/replies');
  await page.getByRole('button', { name: 'Nueva respuesta' }).click();
  const replyForm = page.getByRole('dialog');
  await replyForm.getByLabel('Atajo').fill(shortcut);
  await replyForm.getByLabel('Título').fill('Envío en camino');
  await replyForm.getByLabel('Texto', { exact: true }).fill('Hola {{contact.first_name}}, tu pedido ya salió.');
  await replyForm.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Respuesta creada.')).toBeVisible();
  // exact: the actions cell is named after the shortcut too («Editar /atajo»).
  await expect(page.getByRole('cell', { name: `/${shortcut}`, exact: true })).toBeVisible();

  // A macro: a message, a tag and resolve, from Settings → Macros.
  await page.goto('/settings/macros');
  await page.getByRole('button', { name: 'Nueva macro' }).click();
  const macroForm = page.getByRole('dialog');
  await macroForm.getByLabel('Nombre', { exact: true }).fill(macro);
  await macroForm.getByLabel('Texto', { exact: true }).fill('Te dejo el seguimiento, {{contact.first_name}}.');
  await macroForm.getByRole('button', { name: 'Añadir acción' }).click();
  await macroForm.getByLabel('Añadir etiquetas').fill(tag);
  await macroForm.getByRole('button', { name: 'Añadir acción' }).click();
  await macroForm.getByRole('combobox', { name: '3. Acción' }).click();
  await page.getByRole('option', { name: 'Resolver' }).click();
  await macroForm.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Macro creada.')).toBeVisible();
  await expect(page.getByRole('table').getByText(macro, { exact: true })).toBeVisible();

  // A WhatsApp conversation to use them on.
  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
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
  // The conversation is taken by hand below, so nobody may receive it automatically first.
  await turnOffAutoAssign(page);
  await page.getByRole('tab', { name: 'Conexión' }).click();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);
  const inbound = await page.request.post(`${META}/_fake/inbound`, {
    data: { from, name: contact, text: '¿Cuándo llega mi pedido?' },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);
  const sentText = async (text: string) => {
    const sent = (await (await page.request.get(`${META}/_fake/sent`)).json()) as { Text: string }[];
    return sent.some((s) => s.Text === text);
  };

  await page.goto('/');
  await page.getByRole('link').filter({ hasText: contact }).first().click();
  const thread = page.getByRole('log');
  await expect(thread.getByText('¿Cuándo llega mi pedido?')).toBeVisible();
  await page.getByRole('button', { name: 'Tomar y responder' }).click();

  // `/` and the shortcut: the reply goes in with the contact's first name.
  const box = page.getByRole('textbox', { name: 'Escribe tu respuesta' });
  await box.pressSequentially(`/${shortcut}`);
  await expect(page.getByRole('listbox', { name: 'Respuestas predefinidas' })).toBeVisible();
  await box.press('Enter');
  await expect(box).toHaveValue('Hola Carla, tu pedido ya salió.');
  await page.getByRole('button', { name: 'Enviar', exact: true }).click();
  await expect(thread.getByText('Hola Carla, tu pedido ya salió.')).toBeVisible();
  await expect.poll(() => sentText('Hola Carla, tu pedido ya salió.')).toBe(true);

  // The macro from the panel: preview with the real values, then everything at once.
  const panel = page.getByRole('region', { name: 'Macros' });
  await panel.getByRole('button', { name: new RegExp(macro) }).click();
  const dialog = page.getByRole('dialog', { name: `Aplicar «${macro}»` });
  await expect(dialog.getByText('Enviar: Te dejo el seguimiento, Carla.')).toBeVisible();
  await expect(dialog.getByText(`Etiquetas: ${tag}`)).toBeVisible();
  await dialog.getByRole('button', { name: 'Aplicar' }).click();
  await expect(panel.getByText('Macro aplicada: 3 acciones.')).toBeVisible();
  await expect(thread.getByText('Te dejo el seguimiento, Carla.')).toBeVisible();
  await expect.poll(() => sentText('Te dejo el seguimiento, Carla.')).toBe(true);
  await expect(page.getByRole('button', { name: 'Reabrir' })).toBeVisible();
  await expect(page.getByRole('list', { name: 'Etiquetas de la conversación' }).getByText(tag)).toBeVisible();

  // Clean up: the reply, the macro and the fake number, for the next run.
  await page.goto('/settings/replies');
  await page.getByRole('button', { name: `Borrar /${shortcut}` }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Borrar' }).click();
  await expect(page.getByText('Respuesta borrada.')).toBeVisible();
  await page.goto('/settings/macros');
  await page.getByRole('button', { name: `Borrar ${macro}` }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Borrar' }).click();
  await expect(page.getByText('Macro borrada.')).toBeVisible();
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});

// Spec 0026 runs here too, for the same reason: it needs conversations on the fake number.
test('an agent resolves one conversation and the next opens, then resolves two more at once', async ({ page }) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp bulk ${stamp}`;
  const contacts = ['Ana', 'Bruno', 'Carla'].map((first, i) => ({
    name: `${first} Masiva ${stamp}`,
    from: `549117${String(stamp + i).slice(-7)}`,
  }));

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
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
  await page.getByRole('tab', { name: 'Conexión' }).click();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);
  // Three contacts write, one after the other: three conversations.
  for (const contact of contacts) {
    const inbound = await page.request.post(`${META}/_fake/inbound`, {
      data: { from: contact.from, name: contact.name, text: 'Hola, ¿siguen abiertos?' },
    });
    expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);
  }

  await page.goto('/');
  const row = (contact: { name: string }) => page.locator('[data-conversation-id]').filter({ hasText: contact.name });
  for (const contact of contacts) await expect(row(contact)).toBeVisible();

  // Resolving the open one opens another of the list (on by default).
  const [ana, bruno, carla] = contacts as [
    (typeof contacts)[number],
    (typeof contacts)[number],
    (typeof contacts)[number],
  ];
  await row(ana).getByRole('link').click();
  const heading = page.locator('header').getByRole('heading');
  await expect(heading).toHaveText(ana.name);
  await page.locator('header').getByRole('button', { name: 'Resolver' }).click();
  // The company is shared with the other journeys, so the next one may be any of the list.
  await expect(heading).not.toHaveText(ana.name);
  await expect(heading).toBeVisible();
  await expect(row(ana)).toHaveCount(0);

  // The other two at once, from the bar.
  await row(bruno).getByRole('checkbox').check();
  await row(carla).getByRole('checkbox').check();
  const bar = page.getByRole('region', { name: 'Conversaciones seleccionadas' });
  await expect(bar.getByText('2 seleccionadas')).toBeVisible();
  await bar.getByRole('button', { name: 'Resolver' }).click();
  await page
    .getByRole('alertdialog', { name: '¿Resolver 2 conversaciones?' })
    .getByRole('button', { name: 'Aplicar' })
    .click();
  await expect(bar.getByText('2 cambiadas')).toBeVisible();
  await expect(row(bruno)).toHaveCount(0);
  await expect(row(carla)).toHaveCount(0);

  // Leave the fake number free for the next run.
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});

// Spec 0027 runs here too, for the same reason: it needs conversations on the fake number.
test('a connected agent receives a new conversation by themselves, and while Busy the next one waits', async ({
  page,
  browser,
}) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp reparto ${stamp}`;
  const first = { name: `Elena Reparto ${stamp}`, from: `549118${String(stamp).slice(-7)}` };
  const second = { name: `Fede Reparto ${stamp}`, from: `549118${String(stamp + 1).slice(-7)}` };

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  // The agent stays on the inbox screen, connected, for the whole journey.
  const agent = await newAgent(page, browser);

  // The agent is the only member: new inboxes hand out conversations from the start.
  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Nombre', { exact: true }).fill(name);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByRole('checkbox', { name: new RegExp(agent.name) }).check();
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
  await page.getByRole('tab', { name: 'Asignación' }).click();
  await expect(page.getByRole('checkbox', { name: 'Asignar conversaciones automáticamente' })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: `${agent.name} recibe automáticamente` })).toBeChecked();

  await page.getByRole('tab', { name: 'Conexión' }).click();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);
  const write = async (contact: { name: string; from: string }) => {
    const inbound = await page.request.post(`${META}/_fake/inbound`, {
      data: { from: contact.from, name: contact.name, text: 'Hola, ¿me ayudan?' },
    });
    expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);
  };

  // The first contact writes: the conversation is the agent's without anyone taking it.
  await write(first);
  const row = (contact: { name: string }) =>
    agent.page.locator('[data-conversation-id]').filter({ hasText: contact.name });
  // The list follows the change live; a reload covers a slow job without hiding a missing one.
  await expect(async () => {
    await agent.page.reload();
    await agent.page.getByRole('button', { name: /^Mías/ }).click();
    await expect(row(first)).toBeVisible({ timeout: 5_000 });
  }).toPass({ timeout: 30_000 });

  // Busy: the agent keeps that conversation, and the next one waits with its reason.
  await userMenu(agent.page).click();
  await agent.page.getByRole('menuitemradio', { name: 'Ocupado' }).click();
  await expect(userMenu(agent.page)).toHaveAccessibleName(/Ocupado/);
  await write(second);

  await page.getByRole('tab', { name: 'Asignación' }).click();
  const queue = page.getByRole('region', { name: 'Cola de asignación' });
  await expect(async () => {
    await page.getByRole('button', { name: 'Actualizar' }).click();
    const waiting = queue.getByRole('row').filter({ hasText: second.name });
    await expect(waiting).toContainText('nadie conectado', { timeout: 2_000 });
  }).toPass({ timeout: 30_000 });
  await expect(queue.getByRole('row').filter({ hasText: agent.name })).toContainText('Ocupado');
  await expect(row(first)).toBeVisible();
  await expect(row(second)).toHaveCount(0);

  // Leave the fake number free and the company as it was.
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
  await page.goto('/settings/members');
  await page.getByRole('button', { name: `Quitar a ${agent.name}` }).click();
  await page.getByRole('button', { name: 'Sí, quitar' }).click();
  await expect(page.getByText(agent.email)).toHaveCount(0);
  await agent.context.close();
});

// Spec 0029 runs here too, for the same reason: a picture with its caption, a location drawn
// with tiles from a test server, and a ZIP the inbox does not accept, from the fake Meta.
test('a contact sends a picture, a location and a ZIP, and the agent sees each one', async ({ page }) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  // The backend runs with MAP_TILES_URL=https://tiles.e2e.test/{z}/{x}/{y}.png (scripts/e2e.sh):
  // the browser gets the tiles from here, never from OpenStreetMap.
  const tiles: string[] = [];
  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==',
    'base64',
  );
  await page.route('https://tiles.e2e.test/**', (route) => {
    tiles.push(route.request().url());
    return route.fulfill({ status: 200, contentType: 'image/png', body: png });
  });

  const stamp = Date.now();
  const name = `WhatsApp archivos ${stamp}`;
  const contact = `Dora ${stamp}`;
  const from = `549118${String(stamp).slice(-7)}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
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
  // The new inbox accepts every kind but archives (spec 0029 §9).
  await expect(page.getByRole('checkbox', { name: 'Imágenes' })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: 'Comprimidos (ZIP)' })).not.toBeChecked();
  await page.getByRole('tab', { name: 'Conexión' }).click();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);

  const send = async (data: Record<string, unknown>) => {
    const inbound = await page.request.post(`${META}/_fake/inbound`, { data: { from, name: contact, ...data } });
    expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);
  };
  await send({ file: 'image', caption: `Así llegó la caja ${stamp}` });
  await send({ latitude: -34.6037, longitude: -58.3816, place: 'Obelisco', address: 'Av. 9 de Julio s/n' });
  await send({ file: 'archive' });

  await page.goto('/');
  await page.getByRole('link').filter({ hasText: contact }).first().click();
  const thread = page.getByRole('log');

  // The picture shows once it is downloaded, with its caption, and opens large.
  await expect(thread.getByText(`Así llegó la caja ${stamp}`)).toBeVisible();
  const open = thread.getByRole('button', { name: /^Ver .+ en grande$/ });
  await expect(open).toBeVisible({ timeout: 15_000 });
  await expect
    .poll(() => open.locator('img').evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 0))
    .toBe(true);
  await open.click();
  await expect(page.getByRole('dialog').getByRole('img')).toBeVisible();
  await page.getByRole('button', { name: 'Cerrar' }).click();

  // The location: the map from the test tiles and the two links.
  const map = thread.getByRole('link', { name: 'Mapa de Obelisco' });
  await expect(map).toBeVisible();
  await expect.poll(() => tiles.length).toBeGreaterThan(0);
  await expect(thread.getByText('Av. 9 de Julio s/n')).toBeVisible();
  await expect(thread.getByRole('link', { name: 'Abrir en OpenStreetMap' })).toHaveAttribute(
    'href',
    /openstreetmap\.org.*-34\.6037/,
  );
  await expect(thread.getByRole('link', { name: 'Abrir en Google Maps' })).toHaveAttribute(
    'href',
    /google\.com\/maps.*-34\.6037/,
  );

  // The ZIP is not downloaded: the thread says so, and the admin can change the kinds.
  await expect(thread.getByText('El cliente envió un archivo comprimido y esta bandeja no los acepta.')).toBeVisible();
  await expect(thread.getByRole('link', { name: 'Cambiar los archivos que acepta' })).toBeVisible();

  // Leave the fake number free for the next run.
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});

// Spec 0030 runs here too, for the same reason: it needs conversations on the fake number.
test('an assigned agent sees the notice on the bell, reads it, and a medium turned off stays quiet', async ({
  page,
  browser,
}) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp avisos ${stamp}`;
  const contact = { name: `Gema Avisos ${stamp}`, from: `549119${String(stamp).slice(-7)}` };

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);
  const agent = await newAgent(page, browser);

  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Nombre', { exact: true }).fill(name);
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByRole('checkbox', { name: new RegExp(agent.name) }).check();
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
  // The admin hands the conversation over by hand below.
  await turnOffAutoAssign(page);
  await page.getByRole('tab', { name: 'Conexión' }).click();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);
  const write = async (text: string) => {
    const inbound = await page.request.post(`${META}/_fake/inbound`, {
      data: { from: contact.from, name: contact.name, text },
    });
    expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);
  };

  // An unassigned conversation gives the agent nothing: new conversations are off by default.
  await write('Hola, ¿me ayudan?');
  const bell = agent.page.getByTestId('notification-bell');
  await expect(bell).toHaveAccessibleName('Avisos');

  // The admin assigns it to the agent: one notice on the bell, live.
  await page.goto('/');
  await page.locator('[data-conversation-id]').filter({ hasText: contact.name }).getByRole('link').click();
  await expect(page.locator('header').getByRole('heading')).toHaveText(contact.name);
  await page.locator('header').getByRole('button', { name: 'Asignar' }).click();
  await page.getByRole('menuitem', { name: agent.name }).click();
  await expect(page.locator('header').getByText(`Asignada a: ${agent.name}`)).toBeVisible();
  // The bell follows the change live; a reload covers a slow job without hiding a missing one.
  await expect(async () => {
    await agent.page.reload();
    await expect(bell).toHaveAccessibleName('Avisos: 1 sin leer', { timeout: 5_000 });
  }).toPass({ timeout: 30_000 });

  // From the center to the conversation: the notice is read and the bell is empty again.
  await bell.click();
  const center = agent.page.getByRole('dialog', { name: 'Avisos' });
  await expect(center.getByText('Te asignaron esta conversación')).toBeVisible();
  await center.getByRole('button', { name: new RegExp(contact.name) }).click();
  await expect(agent.page.locator('header').getByRole('heading')).toHaveText(contact.name);
  await expect(bell).toHaveAccessibleName('Avisos');

  // The agent turns off new messages on the panel: the next message adds nothing.
  await agent.page.goto('/settings/notifications');
  await agent.page.getByRole('checkbox', { name: 'Mensaje nuevo en mis conversaciones por Panel' }).uncheck();
  await agent.page.getByRole('button', { name: 'Guardar' }).click();
  await expect(agent.page.getByText('Preferencias guardadas.')).toBeVisible();
  await write('¿Siguen ahí?');
  await agent.page.goto('/');
  await expect(agent.page.locator('[data-conversation-id]').filter({ hasText: contact.name })).toContainText(
    '¿Siguen ahí?',
  );
  // The notice job runs right after the message; give it the time a live notice takes above.
  await agent.page.waitForTimeout(3_000);
  await agent.page.reload();
  await expect(bell).toHaveAccessibleName('Avisos');

  // Leave the fake number free and the company as it was.
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
  await page.goto('/settings/members');
  await page.getByRole('button', { name: `Quitar a ${agent.name}` }).click();
  await page.getByRole('button', { name: 'Sí, quitar' }).click();
  await expect(page.getByText(agent.email)).toHaveCount(0);
  await agent.context.close();
});

// Spec 0031 runs here too: a rule and the greeting act on a message of the fake number.
test('an admin creates a rule, tests and turns it on, and a message gets the greeting, the tag and the rule line', async ({
  page,
}) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp reglas ${stamp}`;
  const contact = `Elena ${stamp}`;
  const from = `549117${String(stamp).slice(-7)}`;
  const rule = `Facturas ${stamp}`;
  const tag = `fact-${String(stamp).slice(-6)}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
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

  // Business hours: always open, with a greeting (spec 0031 §5.7).
  await page.getByRole('tab', { name: 'Horario' }).click();
  await page.getByRole('checkbox', { name: 'Siempre abierta' }).check();
  await page.getByLabel('Mensaje de bienvenida').fill('Hola {{contact.first_name}}, ya te leemos.');
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Guardado.')).toBeVisible();
  await page.getByRole('tab', { name: 'Conexión' }).click();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);

  // The rule: the message mentions «factura» and comes to this inbox → a tag.
  await page.goto('/settings/automations');
  await page.getByRole('button', { name: 'Nueva regla' }).click();
  const form = page.getByRole('dialog');
  await form.getByLabel('Nombre', { exact: true }).fill(rule);
  await form.getByRole('button', { name: 'Agregar condición' }).first().click();
  await form.getByLabel('Valores').fill('factura');
  await form.getByRole('button', { name: 'Agregar condición' }).first().click();
  await form.getByRole('combobox', { name: 'Campo' }).nth(1).click();
  await page.getByRole('option', { name: 'Bandeja', exact: true }).click();
  await form.getByRole('checkbox', { name, exact: true }).check();
  await form.getByLabel('Etiquetas').fill(tag);
  await form.getByRole('button', { name: 'Probar' }).click();
  await expect(form.getByText(/No se cambió nada|No se cumpliría/)).toBeVisible();
  await form.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Regla creada. Está desactivada: pruébala y actívala.')).toBeVisible();
  await page.getByRole('checkbox', { name: `Activar ${rule}` }).click();
  await expect(page.getByRole('checkbox', { name: `Activar ${rule}` })).toBeChecked();

  const inbound = await page.request.post(`${META}/_fake/inbound`, {
    data: { from, name: contact, text: 'Necesito mi FACTURA de marzo' },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);

  await page.goto('/');
  await page.getByRole('link').filter({ hasText: contact }).first().click();
  const thread = page.getByRole('log');
  await expect(thread.getByText('Hola Elena, ya te leemos.')).toBeVisible({ timeout: 15_000 });
  await expect(thread.getByText('Bienvenida automática')).toBeVisible();
  await expect(page.getByRole('list', { name: 'Etiquetas de la conversación' }).getByText(tag)).toBeVisible({
    timeout: 15_000,
  });
  await page.reload();
  await expect(page.getByRole('log').getByText(`La regla «${rule}» actuó en esta conversación`)).toBeVisible({
    timeout: 15_000,
  });

  // Leave the company as it was: no rule, and the fake number free.
  await page.goto('/settings/automations');
  await page.getByRole('button', { name: `Borrar ${rule}` }).click();
  await page.getByRole('button', { name: 'Borrar', exact: true }).click();
  await expect(page.getByText('Regla borrada.')).toBeVisible();
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});

test('an agent finds a message with /, opens it marked in its conversation, and finds the conversation by number', async ({
  page,
}) => {
  const up = await page.request.get(`${META}/_fake/sent`).catch(() => null);
  test.skip(!up?.ok(), 'the fake Meta is not running (make whatsapp-fake)');
  await page.request.post(`${META}/_fake/token`, { data: { token: TOKEN, ok: true } });

  const stamp = Date.now();
  const name = `WhatsApp búsqueda ${stamp}`;
  const contact = `Rocío ${stamp}`;
  const from = `549118${String(stamp).slice(-7)}`;
  const code = String(stamp).slice(-7);

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const create = async () => {
    await page.goto('/settings/inboxes/new');
    await page.getByRole('radio', { name: 'WhatsApp' }).check();
    await page.getByRole('button', { name: 'Siguiente' }).click();
    await page.getByLabel('Identificador del número de teléfono').fill('100000000000001');
    await page.getByLabel('Identificador de la cuenta de WhatsApp Business').fill('200000000000001');
    await page.getByLabel('Token de acceso').fill(TOKEN);
    await page.getByLabel('Clave secreta de la app').fill(APP_SECRET);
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
  // A new inbox opens on its settings tab; the webhook URL is on Connection.
  await page.getByRole('tab', { name: 'Conexión' }).click();
  const webhook = await page.getByRole('textbox', { name: 'URL del webhook' }).inputValue();
  expect((await page.request.post(`${META}/_fake/webhook`, { data: { url: webhook } })).ok()).toBe(true);

  const inbound = await page.request.post(`${META}/_fake/inbound`, {
    data: { from, name: contact, text: `Hola, mi pedido es el ${code} y la Facturación no llegó` },
  });
  expect(((await inbound.json()) as { omni_status: number }).omni_status).toBe(200);

  // `/` from the inbox opens the search; words in any order, without accents.
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await page.keyboard.press('/');
  await expect(page).toHaveURL(/\/search/);
  await page.getByRole('searchbox', { name: 'Texto de búsqueda' }).fill(`${code} facturacion`);
  const messages = page.getByRole('region', { name: 'Mensajes' });
  await expect(messages.locator('mark', { hasText: code })).toBeVisible({ timeout: 15_000 });
  const result = messages.getByRole('link').filter({ hasText: contact });
  const number = ((await result.textContent()) ?? '').match(/Conversación #(\d+)/)?.[1];
  expect(number).toBeTruthy();

  // Opening it shows the message marked in its conversation.
  await result.click();
  await expect(page).toHaveURL(/\/c\//);
  await expect(page.locator('[data-focused]')).toContainText(code);

  // The conversation by its number, first in its tab.
  await page.goto(`/search?tab=conversations&q=%23${number}`);
  await expect(
    page
      .getByRole('link')
      .filter({ hasText: `#${number}` })
      .first(),
  ).toContainText(contact);

  // Leave the fake number free.
  await page.goto('/settings/inboxes');
  await page.getByRole('link', { name: `Abrir ${name}` }).click();
  await page.getByRole('button', { name: 'Archivar bandeja' }).click();
  await page.getByRole('button', { name: 'Sí, archivar' }).click();
  await expect(page.getByRole('heading', { name: 'Bandejas' })).toBeVisible();
});
