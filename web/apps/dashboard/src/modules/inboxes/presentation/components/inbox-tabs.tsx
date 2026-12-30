import { Tab, TabList } from '@omni/ui/components/tabs';
import { type ReactNode, useId } from 'react';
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
  | 'calls'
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
  return (
    <div>
      <TabList label={t('inboxes.detail.tabs')}>
        {tabs.map((tab) => (
          <Tab
            key={tab}
            id={`${base}-${tab}-tab`}
            selected={selected === tab}
            aria-controls={`${base}-panel`}
            onSelect={() => onSelect(tab)}
          >
            {isWebchatTab(tab) ? t(`webchat.${tab}.title`) : t(`inboxes.detail.${tab}`)}
          </Tab>
        ))}
      </TabList>
      <div role="tabpanel" id={`${base}-panel`} aria-labelledby={`${base}-${selected}-tab`} className="pt-4">
        {children}
      </div>
    </div>
  );
}
