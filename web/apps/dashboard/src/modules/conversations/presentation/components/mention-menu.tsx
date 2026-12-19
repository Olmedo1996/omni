import { useTranslation } from 'react-i18next';

import type { Mentionable } from '../../domain/mentions';
import { cx as cn } from '../view-models/classes';

/**
 * The list `@` opens in a note (spec 0030 §9): people with access to the conversation. The keyboard
 * stays in the composer; this only draws what is active.
 */
export function MentionMenu({
  id,
  people,
  active,
  onPick,
  onHover,
}: {
  id: string;
  people: readonly Mentionable[];
  active: number;
  onPick: (p: Mentionable) => void;
  onHover: (index: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="absolute bottom-full left-0 z-20 mb-1 w-72 rounded-md border bg-popover p-1 shadow-md">
      {people.length === 0 ? (
        <p className="p-2 text-sm text-muted-foreground">{t('conversations.composer.mentionsEmpty')}</p>
      ) : (
        <div
          id={id}
          role="listbox"
          aria-label={t('conversations.composer.mentions')}
          className="max-h-64 overflow-y-auto"
        >
          {people.map((p, i) => (
            <div
              key={p.userId}
              id={`${id}-${i}`}
              role="option"
              aria-selected={i === active}
              tabIndex={-1}
              className={cn('cursor-pointer truncate rounded px-2 py-1.5 text-sm', i === active && 'bg-accent')}
              // onMouseDown keeps the focus in the composer until the click lands.
              onMouseDown={(e) => e.preventDefault()}
              onMouseEnter={() => onHover(i)}
              onClick={() => onPick(p)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') onPick(p);
              }}
            >
              {p.displayName}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
