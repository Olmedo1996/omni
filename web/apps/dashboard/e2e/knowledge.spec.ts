import { createServer, type Server } from 'node:http';

import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0041 against the real backend: an admin writes an article and a FAQ, adds a
// web page served here (the backend runs with AI_ALLOW_PRIVATE_NETWORK=true, so it may read a
// local address) and finds them with the search. Without an embedding model the search finds
// by words; the meaning and the sources of a suggested reply are covered by the Go tests.

const SITE_PORT = 4599;
const SITE = `http://127.0.0.1:${SITE_PORT}`;

function serveSite(word: string): Promise<Server> {
  const html = `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>Devoluciones ${word}</title></head>
<body><nav>Inicio · Contacto</nav><main><h1>Devoluciones</h1><p>Podés devolver un producto ${word} dentro de los 30 días.</p></main>
<footer>Tienda</footer></body></html>`;
  const server = createServer((req, res) => {
    if (req.url !== '/devoluciones') {
      res.writeHead(404);
      res.end();
      return;
    }
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(html);
  });
  return new Promise((resolve) => server.listen(SITE_PORT, '127.0.0.1', () => resolve(server)));
}

test('an admin writes the knowledge base, adds a web page and searches it', async ({ page }) => {
  const stamp = Date.now();
  // A word no other journey writes, so the search finds only this journey's sources.
  const word = `zq${stamp.toString(36)}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const server = await serveSite(word);
  try {
    await page.goto('/settings/knowledge');
    await expect(page.getByRole('heading', { name: 'Conocimiento', level: 1 })).toBeVisible();

    // An article, published at once.
    await page.getByRole('button', { name: 'Nuevo artículo' }).click();
    let dialog = page.getByRole('dialog', { name: 'Nuevo artículo' });
    await dialog.getByLabel('Título').fill(`Envíos ${word}`);
    await dialog.getByLabel('Texto').fill(`Enviamos a todo el país en 48 horas. Código ${word}.`);
    await dialog.getByRole('button', { name: 'Guardar' }).click();
    await expect(page.getByText('Guardado en la base.')).toBeVisible();
    await expect(
      page.getByRole('row', { name: new RegExp(`Envíos ${word}`) }).getByText('Publicado', { exact: true }),
    ).toBeVisible();

    // A FAQ kept as a draft: it is never found.
    await page.getByRole('tab', { name: 'Preguntas frecuentes' }).click();
    await page.getByRole('button', { name: 'Nueva pregunta' }).click();
    dialog = page.getByRole('dialog', { name: 'Nueva pregunta' });
    await dialog.getByLabel('Pregunta').fill(`¿Tienen garantía ${word}?`);
    await dialog.getByLabel('Respuesta').fill(`Sí, 12 meses ${word}.`);
    await dialog.getByLabel('Publicar ahora').uncheck();
    await dialog.getByRole('button', { name: 'Guardar' }).click();
    await expect(
      page.getByRole('row', { name: new RegExp(`garantía ${word}`) }).getByText('Borrador', { exact: true }),
    ).toBeVisible();

    // A web page: read in the background, with its own title.
    await page.getByRole('tab', { name: 'Páginas web' }).click();
    await page.getByRole('button', { name: 'Agregar página' }).click();
    dialog = page.getByRole('dialog', { name: 'Agregar página' });
    await dialog.getByLabel('Dirección de la página').fill(`${SITE}/devoluciones`);
    await dialog.getByRole('button', { name: 'Agregar' }).click();
    const pageRow = page.getByRole('row', { name: new RegExp(`Devoluciones ${word}`) });
    await expect(pageRow.getByText('Lista', { exact: true })).toBeVisible({ timeout: 20_000 });

    // The search finds the article and the page by their words, never the draft.
    await page.getByLabel('Pregunta').fill(word);
    await page.getByRole('button', { name: 'Buscar', exact: true }).click();
    const results = page.getByRole('list', { name: 'Probar la búsqueda' });
    await expect(results.getByText(`Envíos ${word}`, { exact: true })).toBeVisible();
    await expect(results.getByText(`Devoluciones ${word}`, { exact: true })).toBeVisible();
    await expect(results.getByText(new RegExp(`garantía ${word}`))).toHaveCount(0);
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});
