import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { useTranslation } from 'react-i18next';

// Single keys work when you are not typing; Alt and Ctrl keys also while you write (spec 0057).
const GROUPS = [
  [
    'conversations.shortcuts.groups.move',
    [
      ['j · Alt + J', 'conversations.shortcuts.next'],
      ['k · Alt + K', 'conversations.shortcuts.previous'],
      ['Ctrl/⌘ + K', 'conversations.shortcuts.palette'],
      ['/', 'conversations.shortcuts.search'],
    ],
  ],
  [
    'conversations.shortcuts.groups.conversation',
    [
      ['Alt + R', 'conversations.shortcuts.reply'],
      ['Alt + N', 'conversations.shortcuts.note'],
      ['Ctrl/⌘ + Enter', 'conversations.shortcuts.send'],
      ['Alt + E', 'conversations.shortcuts.resolve'],
      ['Alt + O', 'conversations.shortcuts.reopen'],
      ['Alt + A', 'conversations.shortcuts.assignMe'],
    ],
  ],
  [
    'conversations.shortcuts.groups.selection',
    [
      ['x', 'bulk.shortcuts.select'],
      ['Alt + X', 'conversations.shortcuts.markOpen'],
      ['Esc', 'bulk.shortcuts.clear'],
    ],
  ],
  ['conversations.shortcuts.groups.help', [['? · Ctrl/⌘ + /', 'conversations.shortcuts.help']]],
] as const;

/** `?` or Ctrl/⌘ + /: the shortcuts of the inbox, so nobody has to guess them. */
export function ShortcutsHelp({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('conversations.palette.close')}>
        <DialogTitle>{t('conversations.shortcuts.title')}</DialogTitle>
        <DialogDescription>{t('conversations.shortcuts.description')}</DialogDescription>
        <div className="flex flex-col gap-4">
          {GROUPS.map(([group, keys]) => (
            <section key={group} className="flex flex-col gap-2">
              <h3 className="text-muted-foreground text-xs font-medium uppercase">{t(group)}</h3>
              <dl className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-6 gap-y-1.5 text-sm">
                {keys.map(([combo, what]) => (
                  <div key={what} className="contents">
                    <dt>{t(what)}</dt>
                    <dd className="flex flex-wrap justify-end gap-1">
                      {combo.split(' · ').map((k) => (
                        <kbd key={k} className="rounded border bg-muted px-1.5 py-0.5 font-mono text-xs">
                          {k}
                        </kbd>
                      ))}
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}
