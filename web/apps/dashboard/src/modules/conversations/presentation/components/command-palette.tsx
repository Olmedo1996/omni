import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Input } from '@omni/ui/components/input';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export interface Command {
  id: string;
  label: string;
  hint?: string;
  run: () => void;
}

/** Ctrl/Cmd+K: type to filter, arrows to move, Enter to run. Everything the mouse can do. */
export function CommandPalette({
  open,
  onOpenChange,
  commands,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  commands: readonly Command[];
}) {
  const { t } = useTranslation();
  const [query, setQuery] = useState('');
  const [active, setActive] = useState(0);
  const shown = commands.filter((c) => c.label.toLowerCase().includes(query.trim().toLowerCase()));
  const index = Math.min(active, Math.max(shown.length - 1, 0));
  const run = (c: Command | undefined) => {
    if (!c) return;
    onOpenChange(false);
    c.run();
  };
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) {
          setQuery('');
          setActive(0);
        }
        onOpenChange(o);
      }}
    >
      <DialogContent closeLabel={t('conversations.palette.close')}>
        <DialogTitle>{t('conversations.palette.title')}</DialogTitle>
        <DialogDescription className="sr-only">{t('conversations.palette.description')}</DialogDescription>
        <Input
          autoFocus
          aria-label={t('conversations.palette.search')}
          placeholder={t('conversations.palette.search')}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setActive(0);
          }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault();
              setActive(Math.min(index + 1, shown.length - 1));
            } else if (e.key === 'ArrowUp') {
              e.preventDefault();
              setActive(Math.max(index - 1, 0));
            } else if (e.key === 'Enter') {
              e.preventDefault();
              run(shown[index]);
            }
          }}
        />
        <ul id="palette-list" aria-label={t('conversations.palette.title')} className="min-h-0 overflow-y-auto">
          {shown.length === 0 ? (
            <li className="px-2 py-3 text-sm text-muted-foreground">{t('conversations.palette.none')}</li>
          ) : (
            shown.map((c, i) => (
              <li key={c.id}>
                <button
                  type="button"
                  tabIndex={-1}
                  aria-current={i === index ? 'true' : undefined}
                  className={`flex w-full items-center justify-between rounded-md px-2 py-2 text-left text-sm ${i === index ? 'bg-accent text-accent-foreground' : ''}`}
                  onMouseEnter={() => setActive(i)}
                  onClick={() => run(c)}
                >
                  {c.label}
                  {c.hint ? <kbd className="text-xs text-muted-foreground">{c.hint}</kbd> : null}
                </button>
              </li>
            ))
          )}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
