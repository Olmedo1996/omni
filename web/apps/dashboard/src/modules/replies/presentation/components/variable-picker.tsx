import { Button } from '@omni/ui/components/button';
import { BracesIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { VARIABLES } from '../../domain/reply';

/** The closed list of variables; a click writes `{{name}}` where the caret is. */
export function VariablePicker({ onPick }: { onPick: (token: string) => void }) {
  const { t } = useTranslation();
  return (
    <fieldset className="m-0 flex min-w-0 flex-wrap items-center gap-1 border-0 p-0">
      <legend className="mb-1 flex items-center gap-1 text-xs text-muted-foreground">
        <BracesIcon className="size-3" aria-hidden="true" />
        {t('replies.variables.insert')}
      </legend>
      {VARIABLES.map((v) => (
        <Button
          key={v}
          type="button"
          size="sm"
          variant="outline"
          className="h-7 text-xs"
          onClick={() => onPick(`{{${v}}}`)}
        >
          {t(`replies.variables.${v}`)}
        </Button>
      ))}
    </fieldset>
  );
}

/** Writes `token` into a text field at its caret and returns the new value. */
export function insertAtCaret(el: HTMLTextAreaElement | null, value: string, token: string): string {
  const start = el?.selectionStart ?? value.length;
  const end = el?.selectionEnd ?? value.length;
  const next = value.slice(0, start) + token + value.slice(end);
  requestAnimationFrame(() => {
    el?.focus();
    el?.setSelectionRange(start + token.length, start + token.length);
  });
  return next;
}
