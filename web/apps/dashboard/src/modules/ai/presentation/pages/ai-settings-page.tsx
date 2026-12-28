import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Tab, TabList } from '@omni/ui/components/tabs';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { AssistantTab } from './assistant-tab';
import { ExternalTab } from './external-tab';
import { FeaturesTab } from './features-tab';
import { ModelsTab } from './models-tab';
import { PromptsTab } from './prompts-tab';
import { ProvidersTab } from './providers-tab';
import { UsageTab } from './usage-tab';

loadLazyTexts();

const TABS = ['providers', 'models', 'features', 'assistant', 'external', 'prompts', 'usage'] as const;
type TabKey = (typeof TABS)[number];

/** /settings/ai (spec 0040 §9): the company's AI, for admins. */
export function AiSettingsPage() {
  const { t } = useTranslation();
  useDocumentTitle('ai.title');
  const [tab, setTab] = useState<TabKey>('providers');
  return (
    <PageContainer>
      <PageHeader title={t('ai.title')} description={t('ai.description')} />
      <TabList label={t('ai.title')}>
        {TABS.map((k) => (
          <Tab key={k} id={`ai-tab-${k}`} selected={tab === k} aria-controls="ai-tab-panel" onSelect={() => setTab(k)}>
            {t(`ai.tabs.${k}`)}
          </Tab>
        ))}
      </TabList>
      <div role="tabpanel" id="ai-tab-panel" aria-labelledby={`ai-tab-${tab}`}>
        {tab === 'providers' ? <ProvidersTab /> : null}
        {tab === 'models' ? <ModelsTab /> : null}
        {tab === 'features' ? <FeaturesTab /> : null}
        {tab === 'assistant' ? <AssistantTab /> : null}
        {tab === 'external' ? <ExternalTab /> : null}
        {tab === 'prompts' ? <PromptsTab /> : null}
        {tab === 'usage' ? <UsageTab /> : null}
      </div>
    </PageContainer>
  );
}
