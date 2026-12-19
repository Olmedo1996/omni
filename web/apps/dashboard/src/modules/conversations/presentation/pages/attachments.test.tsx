import { File as NodeFile } from 'node:buffer';

import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';

import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

// Spec 0029: the thread shows the files and locations a contact sends, and the composer
// uploads files and sends them with or without text.

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';

const conv = {
  id: 'k1',
  number: 7,
  inbox_id: 'i1',
  contact_id: 'p1',
  status: 'open',
  assignee_id: ME.id,
  last_seq: 1,
  unread: false,
  version: 3,
  last_activity_at: '2026-12-10T10:00:00Z',
  created_at: '2026-12-10T09:00:00Z',
  channel: { templates: false, typing: false, max_text_length: 4096 },
};
const message = (over: Record<string, unknown> = {}) => ({
  id: 'm1',
  conversation_id: 'k1',
  seq: 1,
  direction: 'incoming',
  kind: 'message',
  body: '',
  sender_type: 'contact',
  sender_id: null,
  delivery_status: 'none',
  content_type: 'text',
  created_at: '2026-12-10T10:00:00Z',
  attachments: [],
  mentionIds: [],
  ...over,
});
const file = (over: Record<string, unknown> = {}) => ({
  id: 'f1',
  kind: 'image',
  filename: 'foto.jpg',
  content_type: 'image/jpeg',
  size: 2048,
  status: 'ready',
  ...over,
});
const contact = {
  id: 'p1',
  name: 'Beto Ruiz',
  email: null,
  phone: '+5491100000000',
  blocked: false,
  deleted: false,
  erased: false,
  version: 1,
  identities: [],
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
};
const settings = {
  enabled: true,
  max_bytes: 25 * 1024 * 1024,
  map_tiles_url: 'https://tile.example.com/{z}/{x}/{y}.png',
};

function base(messages: unknown[]) {
  return [
    realtimeHandler,
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({
        items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
        active_tenant_id: ACME,
      }),
    ),
    http.get('*/api/v1/contacts/p1', () => HttpResponse.json(contact)),
    http.get('*/api/v1/conversations/counts', () =>
      HttpResponse.json({ mine: 1, unassigned: 0, open: 1, resolved: 0 }),
    ),
    http.get('*/api/v1/conversations/tags', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/tenant/members', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/teams', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/me/availability', () => HttpResponse.json({ status: 'online' })),
    http.get('*/api/v1/macros', () => HttpResponse.json({ items: [] })),
    http.get('*/api/v1/inboxes/i1', () => HttpResponse.json({}, { status: 404 })),
    http.get('*/api/v1/attachments/settings', () => HttpResponse.json(settings)),
    http.get('*/api/v1/conversations', () => HttpResponse.json({ items: [conv] })),
    http.get('*/api/v1/conversations/k1', () => HttpResponse.json(conv)),
    http.get('*/api/v1/conversations/k1/messages', () => HttpResponse.json({ items: messages, has_more: false })),
  ];
}

function problem(status: number, code: string, meta?: Record<string, string>) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r', ...(meta ? { meta } : {}) },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

// jsdom's FormData and File are not the ones fetch knows: newer Node versions abort the request
// and older ones send the file without its name. The upload tests use Node's own FormData and
// File, as a browser would. Node's FormData is taken from a Response because jsdom replaces the
// global one. Each upload gets its id from its size.
function nodeFile(content: string, name: string, type: string): File {
  return new NodeFile([content], name, { type }) as unknown as File;
}

async function useNodeForms() {
  const NodeFormData = (await new Response(new URLSearchParams('x=1')).formData()).constructor;
  vi.stubGlobal('FormData', NodeFormData);
}

// The size of the one file in a multipart body. request.formData() is left out because Node's
// parser refuses the File it builds while jsdom is loaded.
function fileSize(body: string): number {
  const start = body.indexOf('\r\n\r\n') + 4;
  const end = body.indexOf('\r\n--', start);
  return end - start;
}

function uploads(sizes: number[]) {
  return http.post('*/api/v1/conversations/k1/uploads', async ({ request }) => {
    const size = fileSize(await request.text());
    sizes.push(size);
    return HttpResponse.json(file({ id: `u-${size}`, kind: 'document', filename: 'x', size }), {
      status: 201,
    });
  });
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => {
  server.resetHandlers();
  vi.unstubAllGlobals();
});
afterAll(() => server.close());

function picker(): HTMLInputElement {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]');
  if (!input) throw new Error('no file input');
  return input;
}

describe('files in the thread (spec 0029)', () => {
  it('shows images, documents, files still downloading and files the inbox does not accept', async () => {
    server.use(
      ...base([
        message({
          attachments: [
            file(),
            file({ id: 'f2', kind: 'document', filename: 'factura.pdf', content_type: 'application/pdf', size: 51200 }),
            file({ id: 'f3', status: 'pending', filename: 'video.mp4', kind: 'video' }),
            file({
              id: 'f4',
              status: 'failed',
              failure_reason: 'kind_not_accepted',
              kind: 'archive',
              filename: 'a.zip',
            }),
          ],
        }),
      ]),
    );
    renderApp('/c/k1');
    const img = await screen.findByRole('img', { name: 'foto.jpg' });
    expect(img).toHaveAttribute('src', expect.stringContaining('/api/v1/attachments/f1/content'));
    const download = screen.getByRole('link', { name: 'Descargar factura.pdf' });
    expect(download).toHaveAttribute('href', expect.stringContaining('/api/v1/attachments/f2/content'));
    expect(screen.getByText('factura.pdf')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Descargando archivo…');
    expect(
      screen.getByText('El cliente envió un archivo comprimido y esta bandeja no los acepta.'),
    ).toBeInTheDocument();
  });

  it('shows a location on a map with links to OpenStreetMap and Google Maps, and hides its text', async () => {
    server.use(
      ...base([
        message({
          body: 'Plaza de Mayo, Buenos Aires',
          location: { latitude: -34.6083, longitude: -58.3712, name: 'Plaza de Mayo', address: 'Buenos Aires' },
        }),
      ]),
    );
    renderApp('/c/k1');
    const map = await screen.findByRole('link', { name: 'Mapa de Plaza de Mayo' });
    expect(map).toHaveAttribute('href', expect.stringContaining('openstreetmap.org/?mlat=-34.608300&mlon=-58.371200'));
    expect(map.querySelector('img')).toHaveAttribute(
      'src',
      expect.stringMatching(/^https:\/\/tile\.example\.com\/16\//),
    );
    expect(screen.getByRole('link', { name: 'Abrir en Google Maps' })).toHaveAttribute(
      'href',
      'https://www.google.com/maps/search/?api=1&query=-34.608300,-58.371200',
    );
    expect(screen.getByText('Plaza de Mayo')).toBeInTheDocument();
    expect(screen.queryByText('Plaza de Mayo, Buenos Aires')).not.toBeInTheDocument();
  });
});

describe('files in the composer (spec 0029)', () => {
  it('uploads a file and sends it without text', async () => {
    await useNodeForms();
    const sizes: number[] = [];
    const sent: Record<string, unknown>[] = [];
    server.use(
      ...base([message({ body: 'Hola' })]),
      uploads(sizes),
      http.post('*/api/v1/conversations/k1/messages', async ({ request }) => {
        const b = (await request.json()) as Record<string, unknown>;
        sent.push(b);
        return HttpResponse.json(
          message({ id: 'm2', seq: 2, direction: 'outgoing', sender_type: 'user', sender_id: ME.id }),
          {
            status: 201,
          },
        );
      }),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await screen.findByRole('button', { name: 'Adjuntar archivos' });
    const send = screen.getByRole('button', { name: 'Enviar' });
    expect(send).toBeDisabled();
    await user.upload(picker(), nodeFile('%PDF', 'presupuesto.pdf', 'application/pdf'));
    expect(await screen.findByText('presupuesto.pdf está listo para enviar.')).toBeInTheDocument();
    expect(sizes).toEqual([4]);
    await waitFor(() => expect(send).toBeEnabled());
    await user.click(send);
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]?.attachment_ids).toEqual(['u-4']);
    expect(sent[0]).not.toHaveProperty('body');
    await waitFor(() => expect(screen.queryByText('presupuesto.pdf')).not.toBeInTheDocument());
  });

  it('marks the file the channel cannot send and keeps the draft', async () => {
    await useNodeForms();
    server.use(
      ...base([message({ body: 'Hola' })]),
      uploads([]),
      http.post('*/api/v1/conversations/k1/messages', () =>
        problem(422, 'attachment_not_supported_by_channel', { attachment_id: 'u-2' }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/c/k1');
    await screen.findByRole('button', { name: 'Adjuntar archivos' });
    await user.upload(picker(), [
      nodeFile('a', 'nota.txt', 'text/plain'),
      nodeFile('bb', 'enorme.mov', 'video/quicktime'),
    ]);
    await screen.findByText('enorme.mov está listo para enviar.');
    await screen.findByText('nota.txt está listo para enviar.');
    await user.type(screen.getByRole('textbox', { name: 'Escribe tu respuesta' }), 'Te mando esto');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    expect(await screen.findByText(/Este canal no puede enviar el archivo marcado en rojo/)).toBeInTheDocument();
    expect(screen.getAllByText('Este canal no puede enviar este archivo. Quítalo para enviar.')).toHaveLength(1);
    expect(screen.getByRole('textbox', { name: 'Escribe tu respuesta' })).toHaveValue('Te mando esto');
  });
});
