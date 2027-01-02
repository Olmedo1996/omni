import { Input } from '@omni/ui/components/input';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { cx as cn } from '../view-models/classes';
import {
  EMOJI_GROUPS,
  EMOJIS,
  type EmojiGroup,
  recentEmojis,
  rememberEmoji,
  searchEmojis,
} from '../view-models/emoji-data';

/**
 * The emojis of the composer (spec 0084): the ones used last, groups and a search in Spanish
 * or English. A click puts the emoji where the cursor was; Escape closes it.
 */
export function EmojiPicker({ onPick, onClose }: { onPick: (emoji: string) => void; onClose: () => void }) {
  const { t } = useTranslation();
  const [query, setQuery] = useState('');
  const [recent, setRecent] = useState(() => recentEmojis());
  const [group, setGroup] = useState<EmojiGroup | 'recent'>(() => (recentEmojis().length > 0 ? 'recent' : 'smileys'));
  const found = useMemo(() => searchEmojis(query), [query]);
  const shown = query.trim()
    ? found.map((e) => e.char)
    : group === 'recent'
      ? recent
      : EMOJIS[group].map((e) => e.char);

  const pick = (c: string) => {
    rememberEmoji(c);
    setRecent(recentEmojis());
    onPick(c);
  };

  return (
    <div
      role="dialog"
      aria-label={t('conversations.emoji.title')}
      className="flex flex-col gap-2 rounded-md border bg-popover p-2 shadow-sm"
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.stopPropagation();
          onClose();
        }
      }}
    >
      <Input
        autoFocus
        type="search"
        aria-label={t('conversations.emoji.search')}
        placeholder={t('conversations.emoji.search')}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
      />
      {query.trim() ? null : (
        <div role="tablist" aria-label={t('conversations.emoji.groups')} className="flex flex-wrap gap-1">
          {(['recent', ...EMOJI_GROUPS] as const).map((g) =>
            g === 'recent' && recent.length === 0 ? null : (
              <button
                key={g}
                type="button"
                role="tab"
                aria-selected={group === g}
                onClick={() => setGroup(g)}
                className={cn(
                  'rounded px-2 py-0.5 text-xs',
                  group === g ? 'bg-secondary text-secondary-foreground' : 'text-muted-foreground hover:bg-muted',
                )}
              >
                {t(`conversations.emoji.group.${g}`)}
              </button>
            ),
          )}
        </div>
      )}
      {shown.length === 0 ? (
        <p className="px-1 py-2 text-sm text-muted-foreground">{t('conversations.emoji.none')}</p>
      ) : (
        <div className="grid max-h-48 grid-cols-8 gap-0.5 overflow-y-auto sm:grid-cols-10">
          {shown.map((c) => (
            <button
              key={c}
              type="button"
              aria-label={c}
              onClick={() => pick(c)}
              className="rounded p-1 text-xl leading-none hover:bg-muted"
            >
              {c}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
