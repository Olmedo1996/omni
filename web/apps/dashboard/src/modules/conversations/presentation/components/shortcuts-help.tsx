import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { useTranslation } from 'react-i18next';

const KEYS = [
  ['j', 'conversations.shortcuts.next'],
  ['k', 'conversations.shortcuts.previous'],
  ['Ctrl/⌘ + K', 'conversations.shortcuts.palette'],
  ['Ctrl/⌘ + Enter', 'conversations.shortcuts.send'],
  ['x', 'bulk.shortcuts.select'],
  ['Esc', 'bulk.shortcuts.clear'],
  ['?', 'conversations.shortcuts.help'],
] as const;

/** `?`: the shortcuts of the inbox, so nobody has to guess them. */
export function ShortcutsHelp({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('conversations.palette.close')}>
        <DialogTitle>{t('conversations.shortcuts.title')}</DialogTitle>
        <DialogDescription>{t('conversations.shortcuts.description')}</DialogDescription>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
          {KEYS.map(([keys, what]) => (
            <div key={what} className="contents">
              <dt>
                <kbd className="rounded border bg-muted px-1.5 py-0.5 text-xs">{keys}</kbd>
              </dt>
              <dd>{t(what)}</dd>
            </div>
          ))}
        </dl>
      </DialogContent>
    </Dialog>
  );
}
