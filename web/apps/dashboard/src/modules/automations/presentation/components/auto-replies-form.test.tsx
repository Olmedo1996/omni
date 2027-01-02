import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import type { AutoReplies } from '../../domain/automation';

import { AutoRepliesForm } from './auto-replies-form';

loadLazyTexts();

const EMPTY: AutoReplies = {
  timeZone: '',
  hours: [],
  greeting: '',
  outOfOffice: '',
  autoResolveHours: 0,
  autoResolveMessage: '',
  autoResolveWaiting: false,
  version: 1,
};

describe('automatic close of an inbox (spec 0082)', () => {
  it('turns it on in days, with a closing message', async () => {
    const onSubmit = vi.fn();
    render(<AutoRepliesForm initial={EMPTY} busy={false} onSubmit={onSubmit} />);
    expect(screen.queryByLabelText('Sin actividad durante')).toBeNull();

    await userEvent.click(screen.getByRole('checkbox', { name: 'Resolver solas las conversaciones sin actividad' }));
    const amount = screen.getByLabelText('Sin actividad durante');
    await userEvent.clear(amount);
    await userEvent.type(amount, '3');
    await userEvent.click(screen.getByRole('combobox', { name: 'Unidad' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Días' }));
    await userEvent.type(screen.getByLabelText('Mensaje de cierre'), 'Cerramos por inactividad');
    await userEvent.click(screen.getByRole('button', { name: 'Guardar' }));

    expect(onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({
        autoResolveHours: 72,
        autoResolveMessage: 'Cerramos por inactividad',
        autoResolveWaiting: false,
      }),
    );
  });

  it('shows whole days as days and refuses more than 90', async () => {
    const onSubmit = vi.fn();
    render(<AutoRepliesForm initial={{ ...EMPTY, autoResolveHours: 48 }} busy={false} onSubmit={onSubmit} />);
    const amount = screen.getByLabelText('Sin actividad durante');
    expect(amount).toHaveValue(2);
    expect(screen.getByRole('combobox', { name: 'Unidad' })).toHaveTextContent('Días');

    await userEvent.clear(amount);
    await userEvent.type(amount, '91');
    await userEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText('Elige entre 1 hora y 90 días.')).toBeInTheDocument();
  });

  it('turned off, sends nothing of it', async () => {
    const onSubmit = vi.fn();
    render(
      <AutoRepliesForm
        initial={{ ...EMPTY, autoResolveHours: 24, autoResolveMessage: 'x', autoResolveWaiting: true }}
        busy={false}
        onSubmit={onSubmit}
      />,
    );
    await userEvent.click(screen.getByRole('checkbox', { name: 'Resolver solas las conversaciones sin actividad' }));
    await userEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({ autoResolveHours: 0, autoResolveMessage: '', autoResolveWaiting: false }),
    );
  });
});
