import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import type { ChannelFeatures, OutgoingMessage } from '../../domain/conversation';
import { voiceFile } from '../view-models/voice';
import { Composer } from './composer';
import { VoiceBar } from './voice-bar';

loadLazyTexts();

const whatsapp: ChannelFeatures = { templates: false, typing: false, maxTextLength: 4096, options: true };

describe('emojis in the composer (spec 0084)', () => {
  it('puts the emoji where the cursor is and finds one by its word', async () => {
    const user = userEvent.setup();
    const send = vi.fn<(m: OutgoingMessage) => Promise<unknown>>(() => Promise.resolve({}));
    render(<Composer lastSeenSeq={1} disabledHint={null} send={send} channel={whatsapp} />);
    const box = screen.getByRole('textbox', { name: 'Escribe tu respuesta' });
    await user.type(box, 'Gracias ');
    await user.click(screen.getByRole('button', { name: 'Emojis' }));
    await user.type(await screen.findByRole('searchbox', { name: 'Buscar emoji' }), 'gracias');
    await user.click(screen.getByRole('button', { name: '🙏' }));
    expect(box).toHaveValue('Gracias 🙏');
    fireEvent.keyDown(screen.getByRole('searchbox', { name: 'Buscar emoji' }), { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Elegir un emoji' })).not.toBeInTheDocument());
  });
});

describe('voice notes (spec 0084)', () => {
  it('names the file by its day and length, and keeps Ogg as Ogg', async () => {
    const f = await voiceFile(
      new Blob([new Uint8Array([1, 2])], { type: 'audio/ogg;codecs=opus' }),
      75_000,
      new Date(2027, 0, 2),
    );
    expect(f.name).toBe('nota-de-voz-20270102-1-15.ogg');
    expect(f.type).toBe('audio/ogg');
    const mp4 = await voiceFile(new Blob([new Uint8Array([1])], { type: 'audio/mp4' }), 5_000, new Date(2027, 0, 2));
    expect(mp4.name).toBe('nota-de-voz-20270102-0-05.m4a');
  });

  it('shows the time while recording, then lets one listen and attach', async () => {
    const user = userEvent.setup();
    const onStop = vi.fn();
    const { rerender } = render(
      <VoiceBar
        state={{ step: 'recording', startedAt: Date.now() }}
        onStop={onStop}
        onCancel={() => {}}
        onAttach={() => {}}
      />,
    );
    expect(screen.getByText('Grabando 0:00')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Detener' }));
    expect(onStop).toHaveBeenCalled();
    const file = new File([new Uint8Array([1])], 'nota.ogg', { type: 'audio/ogg' });
    const onAttach = vi.fn();
    rerender(
      <VoiceBar
        state={{ step: 'recorded', file, url: 'blob:x', ms: 1000 }}
        onStop={onStop}
        onCancel={() => {}}
        onAttach={onAttach}
      />,
    );
    await user.click(screen.getByRole('button', { name: 'Adjuntar' }));
    expect(onAttach).toHaveBeenCalledWith(file);
    rerender(
      <VoiceBar state={{ step: 'failed', reason: 'denied' }} onStop={onStop} onCancel={() => {}} onAttach={onAttach} />,
    );
    expect(screen.getByRole('alert')).toHaveTextContent('Permite el micrófono');
  });
});
