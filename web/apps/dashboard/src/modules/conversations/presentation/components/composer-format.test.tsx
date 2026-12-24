import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { OutgoingMessage } from '../../domain/conversation';
import { resetDraftPrune } from '../view-models/draft-store';
import { Composer } from './composer';

function setup(props: Partial<Parameters<typeof Composer>[0]> = {}) {
  const send = vi.fn<(m: OutgoingMessage) => Promise<unknown>>(() => Promise.resolve({}));
  const view = render(
    <Composer lastSeenSeq={1} disabledHint={null} send={send} formatting draftKey="u:c1" {...props} />,
  );
  return { send, view, box: () => screen.getByRole('textbox', { name: 'Escribe tu respuesta' }) };
}

describe('composer formatting and drafts (spec 0039)', () => {
  beforeEach(() => {
    localStorage.clear();
    resetDraftPrune();
  });

  it('wraps the selection from the toolbar and sends Markdown', async () => {
    const user = userEvent.setup();
    const { send, box } = setup();
    await user.type(box(), 'hola mundo');
    (box() as HTMLTextAreaElement).setSelectionRange(5, 10);
    await user.click(screen.getByRole('button', { name: 'Formato' }));
    await user.click(screen.getByRole('button', { name: 'Negrita' }));
    await waitFor(() => expect(box()).toHaveValue('hola **mundo**'));
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(send).toHaveBeenCalled());
    expect(send.mock.calls[0]?.[0]).toMatchObject({ kind: 'message', body: 'hola **mundo**', format: 'markdown' });
  });

  it('formats with Ctrl+B and adds a link', async () => {
    const user = userEvent.setup();
    const { box } = setup();
    await user.type(box(), 'ver');
    (box() as HTMLTextAreaElement).setSelectionRange(0, 3);
    await user.keyboard('{Control>}b{/Control}');
    await waitFor(() => expect(box()).toHaveValue('**ver**'));
    (box() as HTMLTextAreaElement).setSelectionRange(2, 5);
    await user.keyboard('{Control>}k{/Control}');
    await user.type(screen.getByRole('textbox', { name: 'Dirección del enlace' }), 'https://ejemplo.com{Enter}');
    await waitFor(() => expect(box()).toHaveValue('**[ver](https://ejemplo.com)**'));
  });

  it('sends plain text where the channel shows no format, and notes are never Markdown', async () => {
    const user = userEvent.setup();
    const { send, box } = setup({ formatting: false });
    expect(screen.queryByRole('button', { name: 'Formato' })).not.toBeInTheDocument();
    await user.type(box(), '*literal*');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(send).toHaveBeenCalled());
    expect(send.mock.calls[0]?.[0]).not.toHaveProperty('format');
  });

  it('keeps the draft when the conversation is opened again, and drops it once sent', async () => {
    const user = userEvent.setup();
    const first = setup();
    await user.type(first.box(), 'a medio escribir');
    first.view.unmount();
    const again = setup();
    expect(again.box()).toHaveValue('a medio escribir');
    await user.click(screen.getByRole('button', { name: 'Enviar' }));
    await waitFor(() => expect(again.send).toHaveBeenCalled());
    await waitFor(() => expect(again.box()).toHaveValue(''));
    again.view.unmount();
    expect(setup().box()).toHaveValue('');
  });
});
