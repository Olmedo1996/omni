import { Button } from '@omni/ui/components/button';
import { Input } from '@omni/ui/components/input';
import { Label } from '@omni/ui/components/label';
import { PlusIcon, XIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import {
  MAX_LIST_BUTTON,
  MAX_OPTION_DESCRIPTION,
  MAX_OPTION_TITLE,
  MAX_OPTIONS,
  type OptionDraft,
  optionsLook,
  optionsProblems,
} from '../../domain/options';

/**
 * The choices of a message (spec 0062): a title of up to 20 characters and an optional
 * description each, and the list button's text. `buttons` says whether the channel shows buttons;
 * null when the message has no channel yet (a saved reply, a rule), which explains both looks.
 */
export function OptionsEditor({
  id,
  items,
  listButton,
  buttons,
  onChange,
  onRemove,
  strict = false,
}: {
  id: string;
  items: readonly OptionDraft[];
  listButton: string;
  buttons: boolean | null;
  onChange: (items: OptionDraft[], listButton: string) => void;
  onRemove?: () => void;
  /** Shows a missing title too, as after trying to save; otherwise only what is already wrong. */
  strict?: boolean;
}) {
  const { t } = useTranslation();
  const problems = optionsProblems(items);
  const look = buttons === null ? null : optionsLook(items, buttons);
  const set = (i: number, part: Partial<OptionDraft>) =>
    onChange(
      items.map((it, j) => (j === i ? { ...it, ...part } : it)),
      listButton,
    );
  const titleError = (p: 'empty' | 'too_long' | 'duplicate' | null) =>
    p === 'too_long'
      ? t('options.problems.too_long', { max: MAX_OPTION_TITLE })
      : p === 'duplicate' || (p === 'empty' && strict)
        ? t(`options.problems.${p}`)
        : null;
  return (
    <fieldset className="flex flex-col gap-2 rounded-md border bg-muted/30 p-2" data-testid="options-editor">
      <legend className="sr-only">{t('options.title')}</legend>
      <div className="flex items-center gap-2">
        <span aria-hidden="true" className="text-sm font-medium">
          {t('options.title')}
        </span>
        <span className="text-xs text-muted-foreground">
          {t('options.count', { n: items.length, max: MAX_OPTIONS })}
        </span>
        {onRemove ? (
          <Button type="button" size="sm" variant="ghost" className="ml-auto" onClick={onRemove}>
            {t('options.remove')}
          </Button>
        ) : null}
      </div>
      <ol className="flex flex-col gap-2">
        {items.map((it, i) => {
          const n = i + 1;
          const err = titleError(problems.items[i]?.title ?? null);
          const descErr = problems.items[i]?.description
            ? t('options.problems.too_long', { max: MAX_OPTION_DESCRIPTION })
            : null;
          return (
            // Options have no id of their own: the position is their key, as on the server.
            // biome-ignore lint/suspicious/noArrayIndexKey: see above
            <li key={i} className="flex items-start gap-2">
              <span className="mt-2 w-5 shrink-0 text-right text-xs text-muted-foreground">{n}.</span>
              <div className="grid min-w-0 flex-1 gap-1 sm:grid-cols-[minmax(0,12rem)_minmax(0,1fr)]">
                <div className="flex flex-col gap-1">
                  <Label htmlFor={`${id}-t${i}`} className="sr-only">
                    {t('options.itemTitle', { n })}
                  </Label>
                  <Input
                    id={`${id}-t${i}`}
                    value={it.title}
                    maxLength={MAX_OPTION_TITLE}
                    placeholder={t('options.itemTitlePlaceholder')}
                    aria-invalid={err ? true : undefined}
                    aria-describedby={err ? `${id}-te${i}` : undefined}
                    onChange={(e) => set(i, { title: e.target.value })}
                  />
                  {err ? (
                    <span id={`${id}-te${i}`} className="text-xs text-destructive">
                      {err}
                    </span>
                  ) : null}
                </div>
                <div className="flex flex-col gap-1">
                  <Label htmlFor={`${id}-d${i}`} className="sr-only">
                    {t('options.itemDescription', { n })}
                  </Label>
                  <Input
                    id={`${id}-d${i}`}
                    value={it.description}
                    maxLength={MAX_OPTION_DESCRIPTION}
                    placeholder={t('options.itemDescriptionPlaceholder')}
                    aria-invalid={descErr ? true : undefined}
                    onChange={(e) => set(i, { description: e.target.value })}
                  />
                  {descErr ? <span className="text-xs text-destructive">{descErr}</span> : null}
                </div>
              </div>
              <Button
                type="button"
                size="icon"
                variant="ghost"
                aria-label={t('options.removeOne', { n })}
                disabled={items.length === 1 && !onRemove}
                onClick={() => {
                  const next = items.filter((_, j) => j !== i);
                  if (next.length === 0) onRemove?.();
                  else onChange(next, listButton);
                }}
              >
                <XIcon aria-hidden="true" />
              </Button>
            </li>
          );
        })}
      </ol>
      <div className="flex flex-wrap items-end gap-3">
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={items.length >= MAX_OPTIONS}
          onClick={() => onChange([...items, { title: '', description: '' }], listButton)}
        >
          <PlusIcon aria-hidden="true" />
          {t('options.add')}
        </Button>
        {look !== 'buttons' && look !== 'text' ? (
          <div className="flex min-w-48 flex-col gap-1">
            <Label htmlFor={`${id}-lb`} className="text-xs">
              {t('options.listButton')}
            </Label>
            <Input
              id={`${id}-lb`}
              value={listButton}
              maxLength={MAX_LIST_BUTTON}
              placeholder={t('options.listButtonPlaceholder')}
              onChange={(e) => onChange([...items], e.target.value)}
            />
          </div>
        ) : null}
      </div>
      <p className="text-xs text-muted-foreground" data-testid="options-look">
        {t(`options.look.${look ?? 'unknown'}`)}
      </p>
    </fieldset>
  );
}
