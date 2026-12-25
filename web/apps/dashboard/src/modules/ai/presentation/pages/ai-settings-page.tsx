import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { AssistantTab } from './assistant-tab';
import { FeaturesTab } from './features-tab';
import { ModelsTab } from './models-tab';
import { PromptsTab } from './prompts-tab';
import { ProvidersTab } from './providers-tab';
import { UsageTab } from './usage-tab';

loadLazyTexts();

const TABS = ['providers', 'models', 'features', 'assistant', 'prompts', 'usage'] as const;
type Tab = (typeof TABS)[number];

/** /settings/ai (spec 0040 §9): the company's AI, for admins. */
export function AiSettingsPage() {
  const { t } = useTranslation();
  useDocumentTitle('ai.title');
  const [tab, setTab] = useState<Tab>('providers');
  return (
    <PageContainer>
      <PageHeader title={t('ai.title')} description={t('ai.description')} />
      <div role="tablist" aria-label={t('ai.title')} className="flex flex-wrap gap-1 border-b">
        {TABS.map((k) => (
          <button
            key={k}
            type="button"
            role="tab"
            id={`ai-tab-${k}`}
            aria-selected={tab === k}
            aria-controls="ai-tab-panel"
            onClick={() => setTab(k)}
            className="-mb-px border-transparent border-b-2 px-3 py-2 text-sm aria-selected:border-primary aria-selected:font-medium"
          >
            {t(`ai.tabs.${k}`)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="ai-tab-panel" aria-labelledby={`ai-tab-${tab}`}>
        {tab === 'providers' ? <ProvidersTab /> : null}
        {tab === 'models' ? <ModelsTab /> : null}
        {tab === 'features' ? <FeaturesTab /> : null}
        {tab === 'assistant' ? <AssistantTab /> : null}
        {tab === 'prompts' ? <PromptsTab /> : null}
        {tab === 'usage' ? <UsageTab /> : null}
      </div>
    </PageContainer>
  );
}
