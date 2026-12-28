import { expect, type Page, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0048 against the real backend and the fake AI provider of cmd/fakeai (make
// ai-fake): an admin sets up the AI assistant, tries it in the test chat (nothing is sent to
// anyone) and saves it, then hands new conversations to it with an automation rule. Without the
// fake the journey is skipped.

const AI = process.env.FAKE_AI_URL || 'http://127.0.0.1:9095';
const KEY = 'sk-fake-omni-0000000000000000';

async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label }).click();
  await page.getByRole('option', { name: option }).click();
}

test('an admin sets up the AI assistant, tries it and hands it new conversations with a rule', async ({ page }) => {
  const up = await page.request.get(`${AI}/_fake/calls`).catch(() => null);
  test.skip(!up?.ok(), 'the fake AI provider is not running (make ai-fake)');
  await page.request.post(`${AI}/_fake/fail`, { data: {} });

  const stamp = Date.now();
  const provider = `IA asistente ${stamp}`;
  const model = `fake-chat-a${stamp}`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // A provider and a model for suggested replies, which the assistant uses by default.
  await page.goto('/settings/ai');
  await page.getByRole('button', { name: 'Agregar proveedor' }).click();
  const form = page.getByRole('dialog', { name: 'Agregar proveedor' });
  await choose(page, 'Proveedor', 'Compatible con OpenAI');
  await form.getByLabel('Nombre').fill(provider);
  await form.getByLabel('Dirección (URL base)').fill(`${AI}/v1`);
  await form.getByLabel('Clave de API').fill(KEY);
  await form.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Proveedor agregado.')).toBeVisible();
  await page.getByRole('tab', { name: 'Modelos' }).click();
  await page.getByRole('button', { name: 'Agregar modelo' }).click();
  const modelForm = page.getByRole('dialog', { name: 'Agregar modelo' });
  await choose(page, 'Proveedor', provider);
  await modelForm.getByLabel('Modelo').fill(model);
  await modelForm.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Modelo agregado.')).toBeVisible();
  await page.getByRole('tab', { name: 'Funciones y límites' }).click();
  await choose(page, 'Sugerir respuestas', `${model} · ${provider}`);
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Cambios guardados.')).toBeVisible();

  // The assistant tab: the test chat answers with the settings as typed.
  await page.getByRole('tab', { name: 'Asistente' }).click();
  await page.getByLabel('Nombre').fill(`Lucía ${stamp}`);
  await page.getByRole('checkbox', { name: 'Asistente activo' }).check();
  // Spec 0064: it learns from every resolved conversation, and reads what it would remember.
  await choose(page, 'De qué conversaciones aprende', 'De todas las conversaciones resueltas');
  await page.getByLabel('Qué no recordar').fill('Datos de salud');
  // Spec 0064 §4.2: an action, with what it may use; the test chat only simulates it.
  await page.getByRole('checkbox', { name: 'Cambiar la prioridad' }).check();
  await page.getByLabel('Pregunta como cliente').fill('Quiero hablar con un humano');
  await page.getByRole('button', { name: 'Enviar' }).click();
  await expect(page.getByText('Pasaría a una persona: el cliente la pidió')).toBeVisible();
  await page.getByRole('button', { name: 'Empezar de nuevo' }).click();
  await expect(page.getByText('Pasaría a una persona: el cliente la pidió')).toBeHidden();
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Cambios guardados.')).toBeVisible();

  // The rule action, with what it does; it cannot go with an action that closes the conversation.
  await page.goto('/settings/automations');
  await page.getByRole('button', { name: 'Nueva regla' }).first().click();
  await choose(page, '1. Acción', 'Atender con IA');
  await expect(page.getByText(/El asistente de IA responde al cliente con la base de conocimiento/)).toBeVisible();

  // What it did: the inbox view of what it attends now, and its tab in the reports.
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  const view = page.getByRole('button', { name: 'Atendidas por IA' });
  await view.click();
  await expect(view).toHaveAttribute('aria-pressed', 'true');
  await page.goto('/reports?tab=assistant');
  await expect(page.getByRole('tab', { name: 'Asistente de IA', selected: true })).toBeVisible();
  await expect(page.getByText(/La IA no atendió conversaciones|Por qué las traspasó/).first()).toBeVisible();
  await expect(page.getByLabel('Agente')).toHaveCount(0);
});
