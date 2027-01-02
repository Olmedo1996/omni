import { File as NodeFile } from 'node:buffer';
import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';

import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0041 in the panel: an admin writes an article, adds a web page and tries the search;
// an agent only reads what is published.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000002',
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const ARTICLE = {
  id: '0193a6a4-0000-7000-8000-0000000c0001',
  kind: 'article',
  title: 'Envíos',
  body: 'Enviamos a todo el país en 48 horas.',
  status: 'published',
  version: 1,
  chunks: 2,
  embedded: 1,
  created_at: new Date().toISOString(),
  updated_at: new Date().toISOString(),
};

function base(role: 'admin' | 'agent') {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
    http.get('*/api/v1/tenant', () =>
      HttpResponse.json({ id: ACME, name: 'Acme', default_locale: 'es', time_zone: 'UTC', version: 1, my_role: role }),
    ),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/notifications/unread-count', () => HttpResponse.json({ count: 0 })),
    http.get('*/api/v1/knowledge/categories', () => HttpResponse.json({ items: [] })),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
  vi.unstubAllGlobals();
});

// jsdom's FormData and File are not the ones fetch knows (see attachments.test.tsx): the PDF test
// uses Node's own, and reads the multipart body by hand because Node's parser refuses it here.
const nodeFile = (name: string) => new NodeFile(['%PDF-1.4'], name, { type: 'application/pdf' }) as unknown as File;

async function useNodeForms() {
  const NodeFormData = (await new Response(new URLSearchParams('x=1')).formData()).constructor;
  vi.stubGlobal('FormData', NodeFormData);
}

/** Field → value of a multipart body; a file reads as file:<name>. */
async function fields(request: Request): Promise<Record<string, string>> {
  const type = request.headers.get('Content-Type') ?? '';
  const boundary = type.split('boundary=')[1] ?? '';
  const out: Record<string, string> = {};
  for (const part of (await request.text()).split(`--${boundary}`)) {
    const name = /name="([^"]+)"/.exec(part)?.[1];
    if (!name) continue;
    const file = /filename="([^"]*)"/.exec(part)?.[1];
    const value = part.slice(part.indexOf('\r\n\r\n') + 4).replace(/\r\n$/, '');
    out[name] = file === undefined ? value : `file:${file}`;
  }
  return out;
}
afterAll(() => server.close());

describe('Knowledge settings (spec 0041 §9)', () => {
  it('lists the articles, writes a new one, adds a page and tries the search', async () => {
    const created: Record<string, unknown>[] = [];
    let sources: Record<string, unknown>[] = [ARTICLE];
    server.use(
      ...base('admin'),
      http.get('*/api/v1/knowledge/sources', ({ request }) => {
        const kind = new URL(request.url).searchParams.get('kind');
        return HttpResponse.json({ items: sources.filter((s) => s.kind === kind), semantic: true });
      }),
      http.post('*/api/v1/knowledge/sources', async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        created.push(body);
        const s = {
          ...ARTICLE,
          ...body,
          id: `0193a6a4-0000-7000-8000-0000000c000${created.length + 1}`,
          title: body.kind === 'page' ? body.url : body.title,
          status: body.kind === 'page' ? 'fetching' : 'published',
          chunks: 0,
          embedded: 0,
        };
        sources = [...sources, s];
        return HttpResponse.json(s, { status: 201 });
      }),
      http.get('*/api/v1/knowledge/search', () =>
        HttpResponse.json({
          items: [
            {
              source_id: ARTICLE.id,
              kind: 'article',
              title: 'Envíos',
              content: 'Envíos\n\nEn 48 horas.',
              by: 'semantic',
            },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/automation/knowledge');
    const row = (await screen.findByText('Envíos')).closest('tr') as HTMLElement;
    expect(within(row).getByText('Publicado')).toBeInTheDocument();
    expect(within(row).getByText('1 de 2 fragmentos con embeddings')).toBeInTheDocument();
    expect(screen.getByText('Las búsquedas también encuentran por significado.')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Nuevo artículo' }));
    let dialog = await screen.findByRole('dialog', { name: 'Nuevo artículo' });
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    expect(created).toHaveLength(0);
    await user.type(within(dialog).getByLabelText('Título'), 'Devoluciones');
    await user.type(within(dialog).getByLabelText('Texto'), 'Tienes 30 días.');
    await user.click(within(dialog).getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(created).toHaveLength(1));
    expect(created[0]).toEqual({ kind: 'article', title: 'Devoluciones', body: 'Tienes 30 días.', publish: true });
    expect(await screen.findByText('Guardado en la base.')).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Páginas web' }));
    await user.click(await screen.findByRole('button', { name: 'Agregar página' }));
    dialog = await screen.findByRole('dialog', { name: 'Agregar página' });
    await user.type(within(dialog).getByLabelText('Dirección de la página'), 'no es una dirección');
    await user.click(within(dialog).getByRole('button', { name: 'Agregar' }));
    expect(
      await within(dialog).findByText('Escribe una dirección que empiece con http:// o https://.'),
    ).toBeInTheDocument();
    await user.clear(within(dialog).getByLabelText('Dirección de la página'));
    await user.type(within(dialog).getByLabelText('Dirección de la página'), 'https://tienda.example/envios');
    await user.click(within(dialog).getByRole('button', { name: 'Agregar' }));
    await waitFor(() => expect(created).toHaveLength(2));
    expect(created[1]).toEqual({ kind: 'page', url: 'https://tienda.example/envios' });
    expect(await screen.findByText('Leyendo…')).toBeInTheDocument();

    await user.type(screen.getByLabelText('Pregunta'), '¿cuánto tarda el despacho?');
    await user.click(screen.getByRole('button', { name: 'Buscar' }));
    const results = await screen.findByRole('list', { name: 'Probar la búsqueda' });
    expect(within(results).getByText('Envíos')).toBeInTheDocument();
    expect(within(results).getByText('por significado')).toBeInTheDocument();
  });

  it('uploads a PDF, shows why one was refused and replaces its file (§18)', async () => {
    const sent: Record<string, string>[] = [];
    let sources: Record<string, unknown>[] = [];
    let refuse = true;
    const pdf = {
      ...ARTICLE,
      id: '0193a6a4-0000-7000-8000-0000000c0009',
      kind: 'pdf',
      title: 'Manual de garantía',
      file_name: 'manual.pdf',
      body: 'La garantía dura un año.',
    };
    await useNodeForms();
    server.use(
      ...base('admin'),
      http.get('*/api/v1/knowledge/sources', ({ request }) => {
        const kind = new URL(request.url).searchParams.get('kind');
        return HttpResponse.json({ items: sources.filter((s) => s.kind === kind), semantic: false });
      }),
      http.post('*/api/v1/knowledge/sources/pdf', async ({ request }) => {
        sent.push(await fields(request));
        if (refuse) {
          refuse = false;
          return HttpResponse.json(
            { code: 'validation_failed', errors: [{ field: 'file', code: 'no_text' }] },
            { status: 422 },
          );
        }
        sources = [pdf];
        return HttpResponse.json(pdf, { status: 201 });
      }),
      http.put('*/api/v1/knowledge/sources/:id/pdf', async ({ request }) => {
        sent.push(await fields(request));
        const next = { ...pdf, file_name: 'manual-2027.pdf', version: 2 };
        sources = [next];
        return HttpResponse.json(next);
      }),
    );
    const user = userEvent.setup();
    renderApp('/automation/knowledge');
    await user.click(await screen.findByRole('tab', { name: 'PDF' }));
    expect(await screen.findByText('Aún no hay PDF')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Subir PDF' }));
    let dialog = await screen.findByRole('dialog', { name: 'Subir PDF' });
    await user.click(within(dialog).getByRole('button', { name: 'Subir' }));
    expect(await within(dialog).findByText('Elige un archivo PDF.')).toBeInTheDocument();
    expect(sent).toHaveLength(0);

    await user.upload(within(dialog).getByLabelText('Archivo PDF'), nodeFile('manual.pdf'));
    await user.type(within(dialog).getByLabelText('Título'), 'Manual de garantía');
    await user.click(within(dialog).getByRole('button', { name: 'Subir' }));
    expect(await within(dialog).findByText(/El PDF no tiene texto que leer/)).toBeInTheDocument();
    expect(sent[0]).toEqual({ file: 'file:manual.pdf', title: 'Manual de garantía', publish: 'true' });

    await user.click(within(dialog).getByRole('button', { name: 'Subir' }));
    expect(await screen.findByText('PDF guardado en la base.')).toBeInTheDocument();
    const row = (await screen.findByText('Manual de garantía')).closest('tr') as HTMLElement;
    expect(within(row).getByText('manual.pdf')).toBeInTheDocument();

    await user.click(within(row).getByRole('button', { name: 'Reemplazar PDF Manual de garantía' }));
    dialog = await screen.findByRole('dialog', { name: 'Reemplazar PDF' });
    expect(within(dialog).queryByLabelText('Título')).not.toBeInTheDocument();
    await user.upload(within(dialog).getByLabelText('Archivo PDF'), nodeFile('manual-2027.pdf'));
    await user.click(within(dialog).getByRole('button', { name: 'Reemplazar' }));
    expect(await screen.findByText('PDF reemplazado.')).toBeInTheDocument();
    expect(sent[2]).toEqual({ file: 'file:manual-2027.pdf', version: '1' });
    expect(await screen.findByText('manual-2027.pdf')).toBeInTheDocument();
  });

  it('shows an agent what is published, without changes', async () => {
    server.use(
      ...base('agent'),
      http.get('*/api/v1/knowledge/sources', () => HttpResponse.json({ items: [ARTICLE], semantic: false })),
    );
    renderApp('/automation/knowledge');
    expect(await screen.findByText('Envíos')).toBeInTheDocument();
    expect(
      screen.getByText('Solo administradores y supervisores cambian la base. Aquí ves lo publicado.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Nuevo artículo' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Eliminar/ })).not.toBeInTheDocument();
  });
});
