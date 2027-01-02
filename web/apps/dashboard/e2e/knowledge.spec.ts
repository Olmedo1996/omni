import { createServer, type Server } from 'node:http';

import { expect, test } from '@playwright/test';

import { login, useDemoCompany } from './helpers';

// Journey of spec 0041 against the real backend: an admin writes an article and a FAQ, adds a
// web page served here (the backend runs with AI_ALLOW_PRIVATE_NETWORK=true, so it may read a
// local address) and finds them with the search. Without an embedding model the search finds
// by words; the meaning and the sources of a suggested reply are covered by the Go tests.

const SITE_PORT = 4599;
const SITE = `http://127.0.0.1:${SITE_PORT}`;

/** A one-page PDF in Helvetica with the given lines, like the Go tests' pdftest.Build. */
function buildPdf(lines: string[]): Buffer {
  const content = lines.map((l, i) => `BT /F1 12 Tf 72 ${720 - 16 * i} Td (${l}) Tj ET`).join('\n');
  const objects = [
    '<</Type/Catalog/Pages 2 0 R>>',
    '<</Type/Pages/Kids[4 0 R]/Count 1>>',
    '<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>',
    '<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Resources<</Font<</F1 3 0 R>>>>/Contents 5 0 R>>',
    `<</Length ${content.length}>>stream\n${content}\nendstream`,
  ];
  let out = '%PDF-1.4\n';
  const offsets: number[] = [];
  objects.forEach((o, i) => {
    offsets.push(out.length);
    out += `${i + 1} 0 obj${o}endobj\n`;
  });
  const xref = out.length;
  out += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`;
  for (const o of offsets) out += `${String(o).padStart(10, '0')} 00000 n \n`;
  out += `trailer<</Size ${objects.length + 1}/Root 1 0 R>>\nstartxref\n${xref}\n%%EOF\n`;
  return Buffer.from(out, 'latin1');
}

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

test('an admin writes the knowledge base, adds a web page and a PDF and searches them', async ({ page }) => {
  const stamp = Date.now();
  // A word no other journey writes, so the search finds only this journey's sources.
  const word = `zq${stamp.toString(36)}`;
  await login(page);
  await expect(page.getByRole('heading', { name: 'Bandeja' })).toBeVisible();
  await useDemoCompany(page);

  const server = await serveSite(word);
  try {
    await page.goto('/automation/knowledge');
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

    // A PDF: its text is read at once and the file is not kept.
    await page.getByRole('tab', { name: 'PDF' }).click();
    await page.getByRole('button', { name: 'Subir PDF' }).click();
    dialog = page.getByRole('dialog', { name: 'Subir PDF' });
    await dialog.getByLabel('Archivo PDF').setInputFiles({
      name: `garantia-${word}.pdf`,
      mimeType: 'application/pdf',
      buffer: buildPdf([`Manual de garantia ${word}`, 'La garantia cubre defectos de fabrica por un anio.']),
    });
    await dialog.getByRole('button', { name: 'Subir' }).click();
    await expect(page.getByText('PDF guardado en la base.')).toBeVisible();
    const pdfRow = page.getByRole('row', { name: new RegExp(`garantia ${word}`) });
    await expect(pdfRow.getByText('Publicado', { exact: true })).toBeVisible();
    await expect(pdfRow.getByText(`garantia-${word}.pdf`)).toBeVisible();

    // A file that is not a PDF is refused with its reason.
    await page.getByRole('button', { name: 'Subir PDF' }).click();
    dialog = page.getByRole('dialog', { name: 'Subir PDF' });
    await dialog.getByLabel('Archivo PDF').setInputFiles({
      name: 'notas.pdf',
      mimeType: 'application/pdf',
      buffer: Buffer.from('no es un pdf'),
    });
    await dialog.getByRole('button', { name: 'Subir' }).click();
    await expect(dialog.getByText('El archivo no es un PDF.')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();

    // The search finds the article, the page and the PDF by their words, never the draft.
    await page.getByLabel('Pregunta').fill(word);
    await page.getByRole('button', { name: 'Buscar', exact: true }).click();
    const results = page.getByRole('list', { name: 'Probar la búsqueda' });
    await expect(results.getByText(`Envíos ${word}`, { exact: true })).toBeVisible();
    await expect(results.getByText(`Devoluciones ${word}`, { exact: true })).toBeVisible();
    await expect(results.getByText(`garantia ${word}`, { exact: true })).toBeVisible();
    await expect(results.getByText(new RegExp(`garantía ${word}`))).toHaveCount(0);
  } finally {
    await new Promise((resolve) => server.close(resolve));
  }
});
