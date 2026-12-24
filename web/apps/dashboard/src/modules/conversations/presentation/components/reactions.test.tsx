import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import type { Reaction } from '../../domain/reactions';
import { Reactions } from './reactions';

const r = (over: Partial<Reaction>): Reaction => ({
  emoji: '👍',
  actor: 'contact',
  userId: null,
  reactedAt: new Date(),
  delivery: null,
  failureCode: null,
  ...over,
});
const people = new Map([['u2', 'Bruno']]);

describe('reactions under a message (spec 0045)', () => {
  it('shows who reacted and sends the company reaction, the same one again removes it', async () => {
    const user = userEvent.setup();
    const onReact = vi.fn();
    const { rerender } = render(
      <Reactions
        reactions={[r({})]}
        mode={{ kind: 'business' }}
        me="me"
        people={people}
        mine={false}
        onReact={onReact}
      />,
    );
    expect(screen.getByRole('button', { name: '👍: El contacto' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Reaccionar' }));
    await user.click(screen.getByRole('button', { name: 'Reaccionar con ❤️' }));
    expect(onReact).toHaveBeenLastCalledWith('❤️');

    rerender(
      <Reactions
        reactions={[
          r({}),
          r({ actor: 'business', userId: 'u2', emoji: '❤️', delivery: 'failed', failureCode: '131009' }),
        ]}
        mode={{ kind: 'business' }}
        me="me"
        people={people}
        mine={false}
        onReact={onReact}
      />,
    );
    const failed = screen.getByRole('button', { name: '❤️ de Bruno: no se pudo enviar' });
    expect(failed).toHaveAttribute('aria-pressed', 'true');
    await user.click(failed);
    expect(onReact).toHaveBeenLastCalledWith('');
  });

  it('says a note reaction stays with the team and blocks a closed window', async () => {
    const user = userEvent.setup();
    const { rerender } = render(<Reactions reactions={[]} mode={{ kind: 'own' }} me="me" mine onReact={vi.fn()} />);
    await user.click(screen.getByRole('button', { name: 'Reaccionar' }));
    expect(screen.getByText('Solo la ve tu equipo')).toBeInTheDocument();

    rerender(
      <Reactions
        reactions={[]}
        mode={{ kind: 'blocked', reason: 'window_closed' }}
        me="me"
        mine={false}
        onReact={vi.fn()}
      />,
    );
    expect(
      screen.getByRole('button', { name: 'No se puede reaccionar: el contacto no escribió en las últimas 24 horas' }),
    ).toBeDisabled();
  });

  it('shows nothing without reactions or a way to react', () => {
    const { container } = render(<Reactions reactions={[]} mode={null} mine={false} />);
    expect(container).toBeEmptyDOMElement();
  });
});
