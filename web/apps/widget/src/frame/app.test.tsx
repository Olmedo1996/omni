import { render, screen, waitFor } from '@testing-library/preact';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import type { ToPage } from '../shared/protocol';
import { config, visitor } from '../test/fixtures';
import type { Api } from './api';
import { App } from './app';
import { Controller } from './controller';
import { ControllerContext } from './use-controller';

function mount(over: Partial<Api> = {}) {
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
    resolve: vi.fn(async () => {}),
    revoke: vi.fn(async () => {}),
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
  c.receive({ v: 1, type: 'init', key: 'key-1', token: 'tok-1', config, visitor });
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

  it('closes on Escape', async () => {
    const user = userEvent.setup();
    const { posted } = mount();
    await screen.findByRole('heading', { name: 'Hola' });
    await user.keyboard('{Escape}');
    expect(posted).toContainEqual({ v: 1, type: 'close' });
  });
});
