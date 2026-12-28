import AxeBuilder from '@axe-core/playwright';
import { expect, type Page, test } from '@playwright/test';

import { login, newAgent, useDemoCompany } from './helpers';

// Journey of spec 0007 §11 against the real backend: create, edit, note, block, delete, find it
// in "Eliminados", restore; an agent sees no block or delete.

async function seriousViolations(page: Page): Promise<string[]> {
  // Colours are read once the transitions end: a button that was just enabled fades in from half
  // opacity, and axe read it half way, as a contrast failure that a person never sees.
  // A spinner never ends, so only the finite ones are awaited.
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getComputedTiming().iterations !== Number.POSITIVE_INFINITY)
        .map((a) => a.finished.catch(() => undefined)),
    ),
  );
  const { violations } = await new AxeBuilder({ page }).analyze();
  return violations
    .filter((v) => v.impact === 'serious' || v.impact === 'critical')
    .map((v) => `${v.id}: ${v.nodes.map((n) => `${n.target.join(' ')} ${n.html.slice(0, 120)}`).join(', ')}`);
}

test('an admin manages a contact from creation to restoring it; an agent cannot block or delete', async ({
  page,
  browser,
}) => {
  const stamp = Date.now();
  const name = `Cliente ${stamp}`;
  const renamed = `Cliente editado ${stamp}`;
  const email = `cliente-${stamp}@example.com`;

  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  // The agent is invited first: inviting moves the admin to the members page.
  const agent = await newAgent(page, browser);

  await page.getByRole('link', { name: 'Contactos' }).click();
  await expect(page.getByRole('heading', { name: 'Contactos' })).toBeVisible();
  expect(await seriousViolations(page), 'the list').toEqual([]);

  // Create.
  await page.getByRole('button', { name: 'Nuevo contacto' }).click();
  await page.getByLabel('Nombre', { exact: true }).fill(name);
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByRole('button', { name: 'Crear contacto' }).click();
  await expect(page.getByRole('heading', { name: name })).toBeVisible();
  expect(await seriousViolations(page), 'the detail').toEqual([]);

  // Edit.
  await page.getByLabel('Nombre', { exact: true }).fill(renamed);
  await page.getByRole('button', { name: 'Guardar' }).click();
  await expect(page.getByText('Guardado.')).toBeVisible();
  await expect(page.getByRole('heading', { name: renamed })).toBeVisible();

  // Note.
  await page.getByLabel('Nueva nota').fill('Prefiere que le escriban por la tarde');
  await page.getByRole('button', { name: 'Añadir nota' }).click();
  await expect(page.getByText('Prefiere que le escriban por la tarde')).toBeVisible();

  // What the AI remembers (spec 0064): the team adds, edits and deletes with undo.
  const memories = page.getByRole('region', { name: 'Lo que recuerda la IA' });
  await expect(memories.getByText('Todavía no recuerda nada de este contacto.')).toBeVisible();
  await memories.getByRole('button', { name: 'Agregar' }).click();
  await memories.getByLabel('Nuevo recuerdo').fill('Tiene el plan Pro');
  await memories.getByRole('button', { name: 'Guardar' }).click();
  await expect(memories.getByText('Tiene el plan Pro')).toBeVisible();
  await expect(memories.getByText('Equipo')).toBeVisible();
  await memories.getByRole('button', { name: 'Editar «Tiene el plan Pro»' }).click();
  await memories.getByLabel('Editar recuerdo').fill('Tiene el plan Max');
  await memories.getByRole('button', { name: 'Guardar' }).click();
  await expect(memories.getByText('Tiene el plan Max')).toBeVisible();
  await memories.getByRole('button', { name: 'Borrar «Tiene el plan Max»' }).click();
  await memories.getByRole('button', { name: 'Deshacer' }).click();
  await expect(memories.getByText('Tiene el plan Max')).toBeVisible();

  // The history names the fields, never the values.
  await expect(page.getByText(/Datos cambiados: nombre/)).toBeVisible();

  // Block and unblock.
  await page.getByRole('button', { name: 'Bloquear' }).click();
  await page.getByLabel('Motivo (opcional)').fill('spam');
  await page.getByRole('alertdialog').getByRole('button', { name: 'Bloquear' }).click();
  await expect(page.getByText('Motivo: spam')).toBeVisible();
  await page.getByRole('button', { name: 'Desbloquear' }).click();
  await expect(page.getByText('Contacto bloqueado: sus mensajes no se procesan.')).toHaveCount(0);

  // An agent finds it by search but cannot block or delete it.
  await agent.page.goto('/contacts');
  await agent.page.getByLabel('Buscar contactos').fill(email);
  await agent.page.getByRole('link', { name: `Abrir ${renamed}` }).click();
  await expect(agent.page.getByRole('heading', { name: renamed })).toBeVisible();
  for (const label of ['Bloquear', 'Eliminar', 'Eliminar datos personales']) {
    await expect(agent.page.getByRole('button', { name: label })).toHaveCount(0);
  }
  await agent.context.close();

  // Delete: it leaves the list and shows up under "Eliminados".
  await page.getByRole('button', { name: 'Eliminar', exact: true }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Eliminar', exact: true }).click();
  await expect(page.getByText(/Este contacto está eliminado/)).toBeVisible();
  await page.goto('/contacts');
  await page.getByLabel('Buscar contactos').fill(email);
  await expect(page.getByRole('link', { name: `Abrir ${renamed}` })).toHaveCount(0);
  await page.getByRole('button', { name: 'Eliminados' }).click();
  await page.getByRole('link', { name: `Abrir ${renamed}` }).click();

  // Restore.
  await page.getByRole('button', { name: 'Restaurar' }).click();
  await expect(page.getByText(/Este contacto está eliminado/)).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Guardar' })).toBeVisible();
});
