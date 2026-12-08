import { AppColumns } from '@omni/ui/components/app-columns';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@omni/ui/components/empty';
import { InboxIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

/** The inbox, still empty: conversations arrive with spec 0015. */
export function InboxPage() {
  const { t } = useTranslation();
  useDocumentTitle('conversations.inbox.title');
  return (
    <AppColumns
      list={
        <>
          <h1 className="border-b p-4 text-base font-semibold">{t('conversations.inbox.title')}</h1>
          <Empty>
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <InboxIcon aria-hidden="true" />
              </EmptyMedia>
              <EmptyTitle>{t('conversations.inbox.empty')}</EmptyTitle>
              <EmptyDescription>{t('conversations.inbox.emptyDescription')}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        </>
      }
    />
  );
}
