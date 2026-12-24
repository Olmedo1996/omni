import { type KeyboardEvent, type ReactNode, useId, useRef } from 'react';
import { useTranslation } from 'react-i18next';

export type TabId =
  | 'general'
  | 'members'
  | 'assignment'
  | 'connection'
  | 'health'
  | 'webhooks'
  | 'autoReplies'
  | 'survey'
  | 'appearance'
  | 'prechat'
  | 'security'
  | 'install';

type WebchatTab = 'appearance' | 'prechat' | 'security' | 'install';

// The web chat tabs take their names from the web chat texts, which load with the page.
function isWebchatTab(tab: TabId): tab is WebchatTab {
  return tab === 'appearance' || tab === 'prechat' || tab === 'security' || tab === 'install';
}

/**
 * Tabs with the keyboard pattern of WAI-ARIA: arrows, Home and End move between them, and only
 * the selected one is in the tab order.
 */
export function InboxTabs({
  tabs,
  selected,
  onSelect,
  children,
}: {
  /** The tabs the person may see: diagnostics are for administrators only. */
  tabs: readonly TabId[];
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
        ? (index + 1) % tabs.length
        : e.key === 'ArrowLeft'
          ? (index + tabs.length - 1) % tabs.length
          : e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? tabs.length - 1
              : -1;
    if (next < 0) return;
    e.preventDefault();
    const tab = tabs[next] as TabId;
    onSelect(tab);
    refs.current[tab]?.focus();
  };
  return (
    <div>
      <div role="tablist" aria-label={t('inboxes.detail.tabs')} className="flex gap-1 border-b">
        {tabs.map((tab, index) => (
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
            {isWebchatTab(tab) ? t(`webchat.${tab}.title`) : t(`inboxes.detail.${tab}`)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${base}-panel`} aria-labelledby={`${base}-${selected}-tab`} className="pt-4">
        {children}
      </div>
    </div>
  );
}
