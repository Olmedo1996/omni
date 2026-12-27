import { CheckIcon, ListChecksIcon, MousePointerClickIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import type { ChosenOption, MessageOptions } from '../../domain/options';

/** Under a message with options (spec 0062): each choice, the latest one the contact took marked. */
export function OptionChips({ options }: { options: MessageOptions }) {
  const { t } = useTranslation();
  return (
    <div className="mt-2 flex flex-col gap-1" data-testid="message-options">
      <span className="flex items-center gap-1 text-xs font-medium opacity-80">
        <ListChecksIcon className="size-3" aria-hidden="true" />
        {t('options.sent')}
        {options.listButton ? <span className="font-normal">· {options.listButton}</span> : null}
      </span>
      <ul className="flex flex-wrap gap-1">
        {options.items.map((o) => {
          const chosen = o.key === options.chosenKey;
          return (
            <li
              key={o.key}
              title={o.description ?? undefined}
              className={
                chosen
                  ? 'flex items-center gap-1 rounded-full border border-current bg-background/30 px-2 py-0.5 text-xs font-medium'
                  : 'rounded-full border border-current/40 px-2 py-0.5 text-xs opacity-90'
              }
            >
              {chosen ? <CheckIcon className="size-3" aria-label={t('options.chosenLast')} /> : null}
              {o.title}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** On the contact's answer: which option it chose. */
export function ChosenMark({ chosen }: { chosen: ChosenOption }) {
  const { t } = useTranslation();
  return (
    <span className="mb-1 flex items-center gap-1 text-xs font-medium opacity-80" data-testid="chosen-option">
      <MousePointerClickIcon className="size-3" aria-hidden="true" />
      {t('options.chosen', { title: chosen.title })}
    </span>
  );
}
