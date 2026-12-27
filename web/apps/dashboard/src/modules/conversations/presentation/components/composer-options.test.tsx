import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import type { ChannelFeatures, OutgoingMessage } from '../../domain/conversation';
import { Composer } from './composer';
import { ChosenMark, OptionChips } from './message-options';

loadLazyTexts();

const whatsapp: ChannelFeatures = { templates: false, typing: false, maxTextLength: 4096, options: true };

function setup(channel: ChannelFeatures = whatsapp) {
  const send = vi.fn<(m: OutgoingMessage) => Promise<unknown>>(() => Promise.resolve({}));
  render(<Composer lastSeenSeq={1} disabledHint={null} send={send} channel={channel} />);
  return { send, box: () => screen.getByRole('textbox', { name: 'Escribe tu respuesta' }) };
}

describe('composer options (spec 0062)', () => {
  it('sends a message with two options as buttons', async () => {
    const user = userEvent.setup();
    const { send, box } = setup();
    await user.type(box(), '¿Con qué te ayudamos?');
    await user.click(screen.getByRole('button', { name: 'Opciones' }));
    expect(screen.getByTestId('options-look')).toHaveTextContent('El cliente verá botones.');
    const send_ = screen.getByRole('button', { name: 'Enviar' });
    expect(send_).toBeDisabled();
    await user.type(screen.getByRole('textbox', { name: 'Opción 1' }), 'Ventas');
    await user.type(screen.getByRole('textbox', { name: 'Opción 2' }), ' ventas ');
    expect(screen.getByText('Ya hay otra opción con este texto.')).toBeInTheDocument();
    await user.clear(screen.getByRole('textbox', { name: 'Opción 2' }));
    await user.type(screen.getByRole('textbox', { name: 'Opción 2' }), 'Pagos');
    await user.click(send_);
    await waitFor(() => expect(send).toHaveBeenCalled());
    expect(send.mock.calls[0]?.[0]).toMatchObject({
      kind: 'message',
      body: '¿Con qué te ayudamos?',
      options: {
        items: [
          { title: 'Ventas', description: '' },
          { title: 'Pagos', description: '' },
        ],
      },
    });
    await waitFor(() => expect(screen.queryByTestId('options-editor')).not.toBeInTheDocument());
  });

  it('explains a list with descriptions and the numbered text of a channel without buttons', async () => {
    const user = userEvent.setup();
    setup();
    await user.click(screen.getByRole('button', { name: 'Opciones' }));
    await user.type(screen.getByRole('textbox', { name: 'Descripción de la opción 1 (opcional)' }), 'Precios');
    expect(screen.getByTestId('options-look')).toHaveTextContent('lista');
    expect(screen.getByRole('textbox', { name: 'Texto del botón de la lista' })).toBeInTheDocument();
  });

  it('offers text with numbers where the channel has no buttons', async () => {
    const user = userEvent.setup();
    setup({ ...whatsapp, options: false });
    await user.click(screen.getByRole('button', { name: 'Opciones' }));
    expect(screen.getByTestId('options-look')).toHaveTextContent('numeradas');
  });

  it('has no options in a note', async () => {
    const user = userEvent.setup();
    setup();
    await user.click(screen.getByRole('button', { name: 'Nota' }));
    expect(screen.queryByRole('button', { name: 'Opciones' })).not.toBeInTheDocument();
  });

  it('shows the options of a message and what the contact chose', () => {
    render(
      <>
        <OptionChips
          options={{
            items: [
              { key: '1', title: 'Ventas', description: null },
              { key: '2', title: 'Pagos', description: null },
            ],
            listButton: null,
            chosenKey: '2',
            chosenAt: new Date(0),
          }}
        />
        <ChosenMark chosen={{ key: '2', title: 'Pagos' }} />
      </>,
    );
    expect(screen.getByText('Opciones enviadas')).toBeInTheDocument();
    expect(screen.getByLabelText('Elegida')).toBeInTheDocument();
    expect(screen.getByTestId('chosen-option')).toHaveTextContent('Eligió: Pagos');
  });
});
