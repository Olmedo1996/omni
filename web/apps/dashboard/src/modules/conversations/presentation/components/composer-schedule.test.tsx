import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import type { ChannelFeatures, OutgoingMessage } from '../../domain/conversation';
import { ScheduleError } from '../../domain/errors';
import type { ScheduledMessage, ScheduleToSend } from '../../domain/scheduled';
import { Composer } from './composer';
import { ScheduledList } from './scheduled-list';

loadLazyTexts();

const whatsapp: ChannelFeatures = { templates: false, typing: false, maxTextLength: 4096, options: true };

function setup(schedule = vi.fn<(m: ScheduleToSend) => Promise<unknown>>(() => Promise.resolve({}))) {
  const send = vi.fn<(m: OutgoingMessage) => Promise<unknown>>(() => Promise.resolve({}));
  render(<Composer lastSeenSeq={1} disabledHint={null} send={send} channel={whatsapp} schedule={schedule} />);
  return { send, schedule, box: () => screen.getByRole('textbox', { name: 'Escribe tu respuesta' }) };
}

describe('scheduling a reply (spec 0083)', () => {
  it('schedules the text for tomorrow at 9 and clears the editor', async () => {
    const user = userEvent.setup();
    const { schedule, send, box } = setup();
    await user.type(box(), '¿Pudiste verlo?');
    await user.click(screen.getByRole('button', { name: 'Programar envío' }));
    await user.click(await screen.findByRole('button', { name: 'Mañana a las 9:00' }));
    await user.click(screen.getByRole('button', { name: 'Programar' }));
    await waitFor(() => expect(schedule).toHaveBeenCalled());
    const m = schedule.mock.calls[0]?.[0];
    expect(m).toMatchObject({ body: '¿Pudiste verlo?', cancelOnReply: true });
    expect(m?.sendAt.getHours()).toBe(9);
    expect(send).not.toHaveBeenCalled();
    await waitFor(() => expect(box()).toHaveValue(''));
  });

  it('keeps the dialog open with the reason when it is refused', async () => {
    const user = userEvent.setup();
    const { box } = setup(vi.fn(() => Promise.reject(new ScheduleError('too_many_scheduled'))));
    await user.type(box(), 'Hola');
    await user.click(screen.getByRole('button', { name: 'Programar envío' }));
    await user.click(await screen.findByRole('button', { name: 'Programar' }));
    expect(await screen.findByText('Esta conversación ya tiene 10 mensajes programados.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Cancelar' }));
    expect(box()).toHaveValue('Hola');
  });

  it('lists what waits and what did not go', async () => {
    const user = userEvent.setup();
    const onCancel = vi.fn();
    const base: ScheduledMessage = {
      id: 's1',
      authorId: 'me',
      body: '¿Pudiste verlo?',
      format: 'text',
      sendAt: new Date('2027-01-03T12:00:00Z'),
      cancelOnReply: true,
      status: 'pending',
      reason: null,
      version: 1,
    };
    render(
      <ScheduledList
        items={[
          base,
          { ...base, id: 's2', authorId: 'ana', status: 'skipped', reason: 'contact_replied', body: 'Sigo' },
        ]}
        me="me"
        manager={false}
        people={new Map([['ana', 'Ana']])}
        dateText={() => 'sáb 3 ene 9:00'}
        onEdit={() => {}}
        onCancel={onCancel}
      />,
    );
    expect(screen.getByText('Se envía el sáb 3 ene 9:00 · lo programó tú')).toBeInTheDocument();
    expect(screen.getByText('No se envió el sáb 3 ene 9:00: el contacto escribió antes')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Quitar' }));
    expect(onCancel).toHaveBeenCalledWith(expect.objectContaining({ id: 's2' }));
    expect(screen.getAllByRole('button', { name: 'Cancelar envío' })).toHaveLength(1);
  });
});
