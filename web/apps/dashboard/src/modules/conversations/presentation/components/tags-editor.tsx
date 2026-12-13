import { Badge } from '@omni/ui/components/badge';
import { Input } from '@omni/ui/components/input';
import { XIcon } from 'lucide-react';
import { type KeyboardEvent, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { addTag, MAX_TAG_LENGTH, MAX_TAGS } from '../../domain/conversation';

/**
 * The tags of a conversation: chips you can remove and a field that adds a tag with Enter or a
 * comma (or when it loses focus). Suggestions are the most used tags of the company. Every change
 * is reported whole (`onChange(tags)`); the backend keeps exactly that set.
 */
export function TagsEditor({
  tags,
  suggestions,
  disabled,
  onChange,
}: {
  tags: readonly string[];
  suggestions: readonly string[];
  disabled: boolean;
  onChange: (tags: string[]) => void;
}) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState('');
  const listId = useId();
  const full = tags.length >= MAX_TAGS;

  const commit = () => {
    const next = addTag(tags, draft);
    setDraft('');
    if (next.length !== tags.length) onChange(next);
  };
  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' || e.key === ',') {
      e.preventDefault();
      commit();
    } else if (e.key === 'Backspace' && draft === '' && tags.length > 0 && !disabled) {
      onChange(tags.slice(0, -1));
    }
  };

  return (
    <div className="flex flex-col gap-2">
      {tags.length > 0 ? (
        <ul className="flex flex-wrap gap-1" aria-label={t('conversations.tags.list')}>
          {tags.map((tag) => (
            <li key={tag}>
              <Badge variant="secondary" className="gap-1">
                {tag}
                <button
                  type="button"
                  disabled={disabled}
                  aria-label={t('conversations.tags.remove', { tag })}
                  className="rounded-sm opacity-70 hover:opacity-100 focus-visible:outline-2 focus-visible:outline-ring"
                  onClick={() => onChange(tags.filter((x) => x !== tag))}
                >
                  <XIcon className="size-3" aria-hidden="true" />
                </button>
              </Badge>
            </li>
          ))}
        </ul>
      ) : null}
      <Input
        value={draft}
        disabled={disabled || full}
        maxLength={MAX_TAG_LENGTH}
        list={listId}
        aria-label={t('conversations.tags.add')}
        placeholder={full ? t('conversations.tags.full', { max: MAX_TAGS }) : t('conversations.tags.placeholder')}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={onKeyDown}
        onBlur={commit}
      />
      <datalist id={listId}>
        {suggestions
          .filter((s) => !tags.includes(s))
          .map((s) => (
            <option key={s} value={s} />
          ))}
      </datalist>
    </div>
  );
}
