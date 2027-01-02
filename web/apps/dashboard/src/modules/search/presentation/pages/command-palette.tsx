import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { cn } from '@omni/ui/lib/utils';
import { useNavigate } from '@tanstack/react-router';
import { ArrowRightIcon, FileTextIcon, type LucideIcon, MessageCircleIcon, SearchIcon, UserIcon } from 'lucide-react';
import { type KeyboardEvent, useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { useQuickResults } from '../hooks/queries';
import { matchPages, type PalettePage } from '../view-models/palette';

loadLazyTexts();

interface Item {
  id: string;
  group: 'pages' | 'contacts' | 'conversations' | 'all';
  label: string;
  hint?: string;
  icon: LucideIcon;
  run: () => void;
}

/**
 * The menu's search box (spec 0087, Ctrl K): the pages of the menu at once, and the first
 * contacts and conversations from 2 letters, with a way to every result on the search page.
 * Arrows move, Enter opens, Esc closes; the focus stays in the box (WAI-ARIA combobox).
 */
export function CommandPalette({
  open,
  onOpenChange,
  pages,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  pages: PalettePage[];
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const listId = useId();
  const [q, setQ] = useState('');
  const [active, setActive] = useState(0);
  const quick = useQuickResults(open ? q : '');

  useEffect(() => {
    if (!open) {
      setQ('');
      setActive(0);
    }
  }, [open]);

  const text = q.trim();
  const close = () => onOpenChange(false);
  const contacts = text.length >= 2 ? (quick.data?.contacts.items ?? []).slice(0, 4) : [];
  const conversations = text.length >= 2 ? (quick.data?.conversations.items ?? []).slice(0, 4) : [];
  const items: Item[] = [
    ...matchPages(pages, text)
      .slice(0, text ? 6 : 8)
      .map(
        (p): Item => ({
          id: `page-${p.id}`,
          group: 'pages',
          label: p.label,
          hint: t('search.palette.page'),
          icon: FileTextIcon,
          run: p.go,
        }),
      ),
    ...contacts.map(
      (c): Item => ({
        id: `contact-${c.id}`,
        group: 'contacts',
        label: c.name || t('search.contact.noName'),
        hint: c.phone || c.email,
        icon: UserIcon,
        run: () => void navigate({ to: '/contacts/$contactId', params: { contactId: c.id } }),
      }),
    ),
    ...conversations.map(
      (c): Item => ({
        id: `conversation-${c.id}`,
        group: 'conversations',
        label: t('search.palette.conversation', {
          number: c.number,
          contact: c.contactName || t('search.conversation.noName'),
        }),
        icon: MessageCircleIcon,
        run: () => void navigate({ to: '/c/$conversationId', params: { conversationId: c.id } }),
      }),
    ),
    ...(text
      ? [
          {
            id: 'all',
            group: 'all',
            label: t('search.palette.all', { q: text }),
            icon: ArrowRightIcon,
            run: () => void navigate({ to: '/search', search: { q: text } }),
          } satisfies Item,
        ]
      : []),
  ];
  const current = Math.min(active, items.length - 1);
  const pick = (item: Item | undefined) => {
    if (!item) return;
    close();
    item.run();
  };
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const step = e.key === 'ArrowDown' ? 1 : -1;
      setActive((current + step + items.length) % Math.max(items.length, 1));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      pick(items[current]);
    }
  };
  const groups = (['pages', 'contacts', 'conversations', 'all'] as const).map((g) => ({
    g,
    list: items.filter((i) => i.group === g),
  }));
  const optionId = (i: Item) => `${listId}-${i.id}`;
  const searching = text.length >= 2 && quick.isFetching && contacts.length + conversations.length === 0;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('search.palette.close')} className="top-[12vh] max-w-xl gap-0 overflow-hidden p-0">
        <DialogTitle className="sr-only">{t('search.palette.title')}</DialogTitle>
        <DialogDescription className="sr-only">{t('search.palette.placeholder')}</DialogDescription>
        <div className="flex items-center gap-2 border-b px-3.5 py-2.5 pr-10">
          <SearchIcon aria-hidden="true" className="size-4 text-muted-foreground" />
          <input
            role="combobox"
            aria-expanded="true"
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={items[current] ? optionId(items[current]) : undefined}
            aria-label={t('search.palette.title')}
            placeholder={t('search.palette.placeholder')}
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              setActive(0);
            }}
            onKeyDown={onKey}
            className="h-8 min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground md:text-section"
          />
        </div>
        <div
          id={listId}
          role="listbox"
          aria-label={t('search.palette.title')}
          className="max-h-[22rem] overflow-y-auto p-1.5"
        >
          {groups.map(({ g, list }) =>
            list.length === 0 ? null : (
              // biome-ignore lint/a11y/useSemanticElements: a group of options inside a listbox.
              <div key={g} role="group" aria-label={g === 'all' ? undefined : t(`search.palette.${g}`)}>
                {g === 'all' ? <div className="my-1 h-px bg-border" /> : null}
                {g === 'all' ? null : (
                  <div className="px-2 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                    {t(`search.palette.${g}`)}
                  </div>
                )}
                {list.map((item) => {
                  const Icon = item.icon;
                  const on = items[current]?.id === item.id;
                  return (
                    <div
                      key={item.id}
                      id={optionId(item)}
                      role="option"
                      aria-selected={on}
                      tabIndex={-1}
                      onMouseMove={() => setActive(items.indexOf(item))}
                      onClick={() => pick(item)}
                      onKeyDown={() => {}}
                      className={cn(
                        'flex min-h-9 cursor-pointer items-center gap-2.5 rounded-md px-2 py-1.5 text-sm',
                        on && 'bg-accent text-accent-foreground',
                      )}
                    >
                      <Icon aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
                      <span className="min-w-0 flex-1 truncate">{item.label}</span>
                      {item.hint ? <span className="shrink-0 text-xs text-muted-foreground">{item.hint}</span> : null}
                    </div>
                  );
                })}
              </div>
            ),
          )}
          {searching ? (
            <p className="px-2 py-3 text-sm text-muted-foreground">{t('search.palette.searching')}</p>
          ) : null}
          {items.length === 0 ? (
            <p className="px-4 py-6 text-center text-sm text-muted-foreground">{t('search.palette.none')}</p>
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}
