import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { InboxTable } from '../components/inbox-table';
import { useInboxes, useProviders } from '../hooks/queries';
import { errorMessage } from '../view-models/messages';

loadLazyTexts();

/** /settings/inboxes (spec 0008 §9): the inboxes the person can see; admins also create. */
export function InboxesPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('inboxes.list.title');
  const isAdmin = useActiveTenant().data?.role === 'admin';
  const [showArchived, setShowArchived] = useState(false);
  const inboxes = useInboxes(isAdmin && showArchived);
  const providers = useProviders(isAdmin);
  const noChannels = providers.data !== undefined && providers.data.length === 0;

  return (
    <PageContainer>
      <PageHeader title={t('inboxes.list.title')} description={t('inboxes.list.description')} />
      {isAdmin ? (
        <div className="flex flex-wrap items-center gap-4">
          {noChannels ? (
            <>
              <Button type="button" disabled>
                {t('inboxes.list.new')}
              </Button>
              <p className="text-muted-foreground text-sm">{t('inboxes.list.noChannels')}</p>
            </>
          ) : (
            <Button asChild>
              <Link to="/settings/inboxes/new">{t('inboxes.list.new')}</Link>
            </Button>
          )}
          <CheckboxField
            id="inboxes-show-archived"
            label={t('inboxes.list.showArchived')}
            checked={showArchived}
            onCheckedChange={setShowArchived}
          />
        </div>
      ) : null}
      {inboxes.data ? (
        inboxes.data.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t('inboxes.list.empty')}</EmptyTitle>
              <EmptyDescription>
                {isAdmin ? t('inboxes.list.emptyAdmin') : t('inboxes.list.emptyMember')}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <InboxTable inboxes={inboxes.data} />
        )
      ) : inboxes.isError ? (
        <FormError message={translate(errorMessage(inboxes.error))} />
      ) : (
        <p role="status">{t('common.loading')}</p>
      )}
    </PageContainer>
  );
}
