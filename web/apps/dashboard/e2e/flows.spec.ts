import { expect, type Page, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0063 against the real backend: an admin builds a menu flow in the builder,
// tries it with Probar (nothing is sent to anyone), publishes it and picks it in a rule.

async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label }).click();
  await page.getByRole('option', { name: option }).click();
}

test('an admin builds a menu flow, tries it, publishes it and starts it from a rule', async ({ page }) => {
  const name = `Menú ${Date.now()}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  await page.goto('/settings/automations');
  await page.getByRole('tab', { name: 'Flujos' }).click();
  await page.getByRole('button', { name: 'Nuevo flujo' }).click();
  const dialog = page.getByRole('dialog', { name: 'Nuevo flujo' });
  await dialog.getByLabel('Nombre').fill(name);
  await dialog.getByRole('button', { name: 'Crear y abrir' }).click();
  await expect(page.getByTestId('flow-builder')).toBeVisible();
  await expect(page.getByTestId('flow-status')).toHaveText('Borrador');

  // With Start chosen, a block from the palette goes after it, already connected.
  await page.getByTestId('flow-node-start').click();
  await page.getByRole('button', { name: 'Agregar Pregunta con opciones' }).click();
  const panel = page.getByTestId('node-panel');
  await panel.getByLabel('Pregunta', { exact: true }).fill('¿Con quién quieres hablar?');
  await panel.getByLabel('Opción 1', { exact: true }).fill('Ventas');
  await panel.getByLabel('Opción 2', { exact: true }).fill('Soporte');
  await page.getByRole('button', { name: 'Agregar Pasar a una persona' }).click();
  // The canvas is narrow at this window size: framing the whole flow keeps the question in view.
  await page.getByRole('button', { name: 'Encuadrar' }).click();
  await page.getByTestId('flow-node-question-1').click();
  await page.getByRole('button', { name: 'Agregar Fin' }).click();
  await expect(page.getByTestId('flow-save-state')).toHaveText('Guardado');

  // Probar runs the draft as the customer would see it.
  await page.getByRole('button', { name: 'Probar' }).click();
  const probe = page.getByTestId('test-panel');
  await probe.getByRole('button', { name: 'Empezar' }).click();
  await expect(probe.getByText('¿Con quién quieres hablar?')).toBeVisible();
  await expect(page.getByTestId('flow-node-question-1')).toHaveAttribute('data-current', 'true');
  await probe.getByRole('button', { name: 'Ventas' }).click();
  await expect(probe.getByText('Pasaría la conversación a una persona')).toBeVisible();
  await probe.getByRole('button', { name: 'Cerrar la prueba' }).click();

  await page.getByRole('button', { name: 'Publicar' }).click();
  await expect(page.getByTestId('flow-notice')).toContainText('Publicaste la versión 1');
  await expect(page.getByTestId('flow-status')).toHaveText('Publicado v1');

  // The list shows it published, and a rule can start it.
  await page.getByRole('link', { name: 'Volver a los flujos' }).click();
  await expect(page.getByRole('row', { name: new RegExp(name) })).toContainText('Publicado v1');
  await page.getByRole('tab', { name: 'Reglas' }).click();
  await page.getByRole('button', { name: 'Nueva regla' }).first().click();
  await choose(page, '1. Acción', 'Iniciar flujo');
  await choose(page, 'Flujo', name);
});
