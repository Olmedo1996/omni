import { render, screen, waitFor } from '@testing-library/preact';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import type { ToPage } from '../shared/protocol';
import { config, visitor } from '../test/fixtures';
import type { Api } from './api';
import { App } from './app';
import { Controller } from './controller';
import { ControllerContext } from './use-controller';

function mount(over: Partial<Api> = {}, cfg: Partial<typeof config> = {}, who: typeof visitor = visitor) {
  const api: Api = {
    thread: vi.fn(async () => ({ conversation: null, messages: [], more: false, seen_seq: 0 })),
    send: vi.fn(async (id: string, body: string) => ({
      message: {
        id: `s-${id}`,
        seq: 1,
        from: 'visitor' as const,
        body,
        sender_name: null,
        status: 'sent',
        created_at: '2026-12-17T12:00:00Z',
      },
      conversation_id: 'c1',
      ask_email: true,
    })),
    contact: vi.fn(async () => ({ ...visitor, has_email: true })),
    identify: vi.fn(async () => visitor),
    seen: vi.fn(async () => {}),
    typing: vi.fn(async () => {}),
    react: vi.fn(async () => {}),
    answerSurvey: vi.fn(async (id: string, rating: number, comment: string) => ({
      id,
      open: true,
      expires_at: '2027-01-09T12:00:00Z',
      rating,
      comment,
    })),
    resolve: vi.fn(async () => {}),
    revoke: vi.fn(async () => {}),
    upload: vi.fn(async (f: File) => ({
      id: 'f1',
      kind: 'image',
      filename: f.name,
      content_type: f.type,
      size: f.size,
    })),
    content: vi.fn(async () => new Blob(['x'])),
    ...over,
  };
  const posted: ToPage[] = [];
  let n = 0;
  const c = new Controller({
    api: () => api,
    post: (m) => posted.push(m),
    connect: () => ({ close() {} }),
    newId: () => `00000000-0000-4000-8000-00000000000${++n}`,
    visible: () => true,
    setTimeout: (fn, ms) => setTimeout(fn, ms),
    clearTimeout: (id) => clearTimeout(id as ReturnType<typeof setTimeout>),
    navigatorLanguage: 'es-AR',
  });
  render(
    <ControllerContext.Provider value={c}>
      <App />
    </ControllerContext.Provider>,
  );
  c.receive({ v: 1, type: 'init', key: 'key-1', token: 'tok-1', config: { ...config, ...cfg }, visitor: who });
  return { c, api, posted };
}

describe('widget app', () => {
  it('goes from the welcome to a sent message and offers to leave an email', async () => {
    const user = userEvent.setup();
    const { api } = mount();
    expect(await screen.findByRole('heading', { name: 'Hola' })).toBeInTheDocument();
    expect(screen.getByText('Solemos responder en unos minutos')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Empezar conversación' }));
    const box = screen.getByLabelText('Escribe un mensaje…');
    await user.type(box, 'Hola, ¿tienen talle M?{Enter}');

    expect(api.send).toHaveBeenCalledWith(expect.any(String), 'Hola, ¿tienen talle M?');
    const log = screen.getByRole('log', { name: 'Mensajes' });
    await waitFor(() => expect(log).toHaveTextContent('Hola, ¿tienen talle M?'));
    expect(box).toHaveValue('');

    await user.type(screen.getByLabelText('Tu email'), 'ana@example.com');
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(api.contact).toHaveBeenCalledWith({ email: 'ana@example.com' }, false);
    expect(await screen.findByText('Te avisaremos en ana@example.com')).toBeInTheDocument();
  });

  it('shows a failed message with a way to send it again', async () => {
    const user = userEvent.setup();
    const send = vi.fn<Api['send']>().mockRejectedValueOnce(new TypeError('offline'));
    mount({ send });
    await user.click(await screen.findByRole('button', { name: 'Empezar conversación' }));
    await user.type(screen.getByLabelText('Escribe un mensaje…'), 'hola{Enter}');
    await user.click(await screen.findByRole('button', { name: 'Reintentar' }));
    expect(send).toHaveBeenCalledTimes(2);
    expect(send.mock.calls[1]?.[0]).toBe(send.mock.calls[0]?.[0]); // same id: the server keeps one copy
  });

  it('lets the visitor react to an agent message (spec 0045)', async () => {
    const user = userEvent.setup();
    const react = vi.fn<Api['react']>(async () => {});
    const agent = {
      id: 'a1',
      seq: 1,
      from: 'agent' as const,
      body: 'Sí, hay talle M',
      sender_name: 'Ana',
      status: 'sent',
      created_at: '2026-12-17T12:00:00Z',
    };
    mount(
      { react, thread: vi.fn(async () => ({ conversation: null, messages: [agent], more: false, seen_seq: 0 })) },
      {},
      { ...visitor, has_conversation: true },
    );
    await user.click(await screen.findByRole('button', { name: 'Reaccionar al mensaje' }));
    await user.click(screen.getByRole('button', { name: 'Reaccionar con ❤️' }));
    expect(react).toHaveBeenCalledWith('a1', '❤️');
    expect(await screen.findByRole('button', { name: '❤️: tu reacción' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('rates the satisfaction survey in the chat and changes the rating (spec 0079)', async () => {
    const user = userEvent.setup();
    const answerSurvey = vi.fn<Api['answerSurvey']>(async (id, rating, comment) => ({
      id,
      open: true,
      expires_at: '2027-01-09T12:00:00Z',
      rating,
      comment,
    }));
    const survey = {
      id: 'a9',
      seq: 2,
      from: 'agent' as const,
      body: '¿Cómo te atendimos?',
      sender_name: null,
      status: 'sent',
      created_at: '2027-01-02T12:00:00Z',
      survey: { id: 's1', open: true, expires_at: '2027-01-09T12:00:00Z', rating: null, comment: '' },
    };
    mount(
      {
        answerSurvey,
        thread: vi.fn(async () => ({ conversation: null, messages: [survey], more: false, seen_seq: 0 })),
      },
      {},
      { ...visitor, has_conversation: true },
    );
    const send = await screen.findByRole('button', { name: 'Enviar calificación' });
    expect(send).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Calificar con 4 de 5' }));
    await user.type(screen.getByRole('textbox', { name: 'Cuéntanos algo más (opcional)' }), 'Bien');
    await user.click(send);
    expect(answerSurvey).toHaveBeenCalledWith('s1', 4, 'Bien');
    expect(
      await screen.findByText('¡Gracias! Puedes cambiarla mientras la encuesta siga abierta.'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Calificar con 5 de 5' }));
    await user.click(screen.getByRole('button', { name: 'Cambiar calificación' }));
    expect(answerSurvey).toHaveBeenLastCalledWith('s1', 5, 'Bien');
  });

  it('shows a closed survey without a way to answer (spec 0079)', async () => {
    const survey = {
      id: 'a9',
      seq: 2,
      from: 'agent' as const,
      body: '¿Cómo te atendimos?',
      sender_name: null,
      status: 'sent',
      created_at: '2027-01-02T12:00:00Z',
      survey: { id: 's1', open: false, expires_at: '2027-01-01T12:00:00Z', rating: null, comment: '' },
    };
    mount(
      { thread: vi.fn(async () => ({ conversation: null, messages: [survey], more: false, seen_seq: 0 })) },
      {},
      { ...visitor, has_conversation: true },
    );
    expect(await screen.findByText('Esta encuesta ya cerró.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Calificar con 3 de 5' })).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Enviar calificación' })).not.toBeInTheDocument();
  });

  it('closes on Escape', async () => {
    const user = userEvent.setup();
    const { posted } = mount();
    await screen.findByRole('heading', { name: 'Hola' });
    await user.keyboard('{Escape}');
    expect(posted).toContainEqual({ v: 1, type: 'close' });
  });

  it('attaches a picture, sends it and shows it in the conversation (spec 0029)', async () => {
    const user = userEvent.setup();
    const createObjectURL = vi.fn(() => 'blob:widget/1');
    URL.createObjectURL = createObjectURL;
    const send = vi.fn<Api['send']>(async (id) => ({
      message: {
        id: `s-${id}`,
        seq: 1,
        from: 'visitor' as const,
        body: '',
        sender_name: null,
        status: 'sent',
        created_at: '2026-12-17T12:00:00Z',
        attachments: [{ id: 'f1', kind: 'image', filename: 'foto.png', content_type: 'image/png', size: 3 }],
      },
      conversation_id: 'c1',
      ask_email: false,
    }));
    const { api } = mount(
      { send },
      { allow_attachments: true, max_bytes: 1000, accepted_kinds: ['image', 'document'] },
    );
    await user.click(await screen.findByRole('button', { name: 'Empezar conversación' }));
    const input = document.querySelector<HTMLInputElement>('input[type="file"]');
    expect(input?.accept).toBe('image/*,.pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.odt,.ods,.odp');
    if (!input) throw new Error('no file input');
    await user.upload(input, new File(['png'], 'foto.png', { type: 'image/png' }));
    expect(api.upload).toHaveBeenCalled();
    const sendButton = screen.getByRole('button', { name: 'Enviar' });
    await waitFor(() => expect(sendButton).toBeEnabled());
    await user.click(sendButton);
    expect(send).toHaveBeenCalledWith(expect.any(String), '', ['f1']);
    const img = await screen.findByRole('img', { name: 'foto.png' });
    expect(img).toHaveAttribute('src', 'blob:widget/1');
    expect(api.content).toHaveBeenCalledWith('f1');
  });

  it('shows no attach button when the widget does not take files', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: 'Empezar conversación' }));
    expect(screen.queryByRole('button', { name: 'Adjuntar archivo' })).not.toBeInTheDocument();
  });
});
