import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { SnoozeMenu } from './snooze-menu';

// Spec 0052 §9: «Posponer» offers quick times, until the customer replies, or a date.
describe('SnoozeMenu', () => {
  const now = () => new Date(2026, 11, 26, 15, 30);

  it('snoozes until tomorrow at 9 or until the customer replies', async () => {
    const user = userEvent.setup();
    const onSnooze = vi.fn();
    render(<SnoozeMenu snoozed={false} onSnooze={onSnooze} onUnsnooze={vi.fn()} now={now} />);
    await user.click(screen.getByRole('button', { name: 'Posponer' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Hasta mañana a las 9:00' }));
    expect(onSnooze).toHaveBeenLastCalledWith(new Date(2026, 11, 27, 9, 0));
    await user.click(screen.getByRole('button', { name: 'Posponer' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Hasta que el cliente responda' }));
    expect(onSnooze).toHaveBeenLastCalledWith(null);
    expect(screen.queryByRole('menuitem', { name: 'Volver a abrir ahora' })).not.toBeInTheDocument();
  });

  it('refuses a past date and opens again when snoozed', async () => {
    const user = userEvent.setup();
    const onSnooze = vi.fn();
    const onUnsnooze = vi.fn();
    render(<SnoozeMenu snoozed onSnooze={onSnooze} onUnsnooze={onUnsnooze} now={now} />);
    await user.click(screen.getByRole('button', { name: 'Posponer' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Elegir fecha y hora…' }));
    const dialog = await screen.findByRole('dialog', { name: 'Posponer hasta' });
    const at = within(dialog).getByLabelText('Fecha y hora');
    await user.clear(at);
    await user.type(at, '2026-12-01T10:00');
    await user.click(within(dialog).getByRole('button', { name: 'Posponer' }));
    expect(await within(dialog).findByText('Elige una hora futura, como mucho a un año.')).toBeInTheDocument();
    expect(onSnooze).not.toHaveBeenCalled();
    await user.clear(at);
    await user.type(at, '2026-12-30T08:15');
    await user.click(within(dialog).getByRole('button', { name: 'Posponer' }));
    expect(onSnooze).toHaveBeenCalledWith(new Date(2026, 11, 30, 8, 15));

    await user.click(screen.getByRole('button', { name: 'Posponer' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Volver a abrir ahora' }));
    expect(onUnsnooze).toHaveBeenCalled();
  });
});
