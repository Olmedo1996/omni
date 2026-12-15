import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { useTranslation } from 'react-i18next';

import type { CannedReply } from '../../domain/reply';

/** The first words of a text, on one line. */
function snippet(text: string): string {
  const flat = text.replace(/\s+/g, ' ').trim();
  return flat.length > 80 ? `${flat.slice(0, 80)}…` : flat;
}

/**
 * The list the composer opens with `/` (spec 0024 §9): shortcut, title and the first words, with
 * the scope. The keyboard stays in the composer; this only draws what is active.
 */
export function ReplyMenu({
  id,
  replies,
  active,
  loading,
  failed,
  onPick,
  onHover,
  onCreate,
}: {
  id: string;
  replies: readonly CannedReply[];
  active: number;
  loading: boolean;
  failed: boolean;
  onPick: (r: CannedReply) => void;
  onHover: (index: number) => void;
  onCreate: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="absolute inset-x-0 bottom-full z-20 mb-1 overflow-hidden rounded-md border bg-popover text-popover-foreground shadow-md">
      {loading ? (
        <p className="p-3 text-sm text-muted-foreground">{t('replies.menu.loading')}</p>
      ) : failed ? (
        <p role="alert" className="p-3 text-sm">
          {t('replies.menu.error')}
        </p>
      ) : replies.length === 0 ? (
        <div className="flex items-center justify-between gap-2 p-3 text-sm">
          <span className="text-muted-foreground">{t('replies.menu.empty')}</span>
          {/* onMouseDown keeps the focus in the composer until the click lands. */}
          <Button type="button" size="sm" variant="link" onMouseDown={(e) => e.preventDefault()} onClick={onCreate}>
            {t('replies.menu.create')}
          </Button>
        </div>
      ) : (
        <div id={id} role="listbox" aria-label={t('replies.menu.label')} className="max-h-64 overflow-y-auto py-1">
          {replies.map((r, i) => (
            <div
              key={r.id}
              id={`${id}-${i}`}
              role="option"
              aria-selected={i === active}
              tabIndex={-1}
              className="flex cursor-pointer flex-col gap-0.5 px-3 py-2 text-sm aria-selected:bg-accent aria-selected:text-accent-foreground"
              onMouseDown={(e) => e.preventDefault()}
              onMouseEnter={() => onHover(i)}
              onClick={() => onPick(r)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') onPick(r);
              }}
            >
              <span className="flex items-center gap-2">
                <span className="font-mono text-xs">/{r.shortcut}</span>
                <span className="font-medium">{r.title}</span>
                <Badge variant="outline" className="ml-auto">
                  {t(`replies.scopes.${r.scope}`)}
                </Badge>
              </span>
              <span className="truncate text-xs text-muted-foreground">{snippet(r.body)}</span>
            </div>
          ))}
        </div>
      )}
      <p className="sr-only" aria-live="polite">
        {t('replies.menu.hint')}
      </p>
    </div>
  );
}
