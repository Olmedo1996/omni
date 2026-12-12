import { type KeyboardEvent, type ReactNode, useId, useRef } from 'react';
import { useTranslation } from 'react-i18next';

export type TabId = 'general' | 'members' | 'connection';
const TABS: readonly TabId[] = ['general', 'members', 'connection'];

/**
 * Tabs with the keyboard pattern of WAI-ARIA: arrows, Home and End move between them, and only
 * the selected one is in the tab order.
 */
export function InboxTabs({
  selected,
  onSelect,
  children,
}: {
  selected: TabId;
  onSelect: (tab: TabId) => void;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const base = useId();
  const refs = useRef<Record<string, HTMLButtonElement | null>>({});
  const move = (e: KeyboardEvent<HTMLButtonElement>, index: number) => {
    const next =
      e.key === 'ArrowRight'
        ? (index + 1) % TABS.length
        : e.key === 'ArrowLeft'
          ? (index + TABS.length - 1) % TABS.length
          : e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? TABS.length - 1
              : -1;
    if (next < 0) return;
    e.preventDefault();
    const tab = TABS[next] as TabId;
    onSelect(tab);
    refs.current[tab]?.focus();
  };
  return (
    <div>
      <div role="tablist" aria-label={t('inboxes.detail.tabs')} className="flex gap-1 border-b">
        {TABS.map((tab, index) => (
          <button
            key={tab}
            ref={(el) => {
              refs.current[tab] = el;
            }}
            type="button"
            role="tab"
            id={`${base}-${tab}-tab`}
            aria-selected={selected === tab}
            aria-controls={`${base}-panel`}
            tabIndex={selected === tab ? 0 : -1}
            onClick={() => onSelect(tab)}
            onKeyDown={(e) => move(e, index)}
            className="-mb-px border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted-foreground aria-selected:border-primary aria-selected:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
          >
            {t(`inboxes.detail.${tab}`)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${base}-panel`} aria-labelledby={`${base}-${selected}-tab`} className="pt-4">
        {children}
      </div>
    </div>
  );
}
