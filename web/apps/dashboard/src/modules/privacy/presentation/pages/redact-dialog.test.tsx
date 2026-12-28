import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import { type RedactChoice, RedactMessageDialog } from './redact-dialog';

// Spec 0066 §4.5 in the panel: the person selects part of the text, sees how it stays and hides it;
// files are chosen apart, and nothing chosen sends nothing.

describe('RedactMessageDialog', () => {
  it('hides the selected part and a file', async () => {
    const user = userEvent.setup();
    const onRedact = vi.fn((_: RedactChoice) => Promise.resolve());
    const onOpenChange = vi.fn();
    render(
      <RedactMessageDialog
        text="mi pin es 4321"
        files={[{ id: 'f1', name: 'dni.pdf' }]}
        open
        onOpenChange={onOpenChange}
        onRedact={onRedact}
      />,
    );
    const confirm = screen.getByRole('button', { name: 'Ocultar' });
    expect(confirm).toBeDisabled();

    const area = screen.getByRole('textbox', { name: /Texto del mensaje/ }) as HTMLTextAreaElement;
    area.setSelectionRange(10, 14);
    await user.click(screen.getByRole('button', { name: 'Ocultar lo seleccionado' }));
    expect(screen.getByTestId('redact-preview')).toHaveTextContent('mi pin es ****');

    await user.click(screen.getByRole('checkbox', { name: 'dni.pdf' }));
    await user.click(screen.getByRole('button', { name: 'Ocultar' }));
    expect(onRedact).toHaveBeenCalledWith({ ranges: [{ start: 10, end: 14 }], allText: false, attachmentIds: ['f1'] });
    await vi.waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });

  it('hides the whole text', async () => {
    const user = userEvent.setup();
    const onRedact = vi.fn((_: RedactChoice) => Promise.resolve());
    render(<RedactMessageDialog text="clave Hola123" files={[]} open onOpenChange={() => {}} onRedact={onRedact} />);
    await user.click(screen.getByRole('checkbox', { name: 'Todo el texto' }));
    expect(screen.getByTestId('redact-preview')).toHaveTextContent('********');
    await user.click(screen.getByRole('button', { name: 'Ocultar' }));
    expect(onRedact).toHaveBeenCalledWith({ ranges: [], allText: true, attachmentIds: [] });
  });
});
