import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { getRouteApi } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { UnsubscribeNotFoundError } from '../../domain/errors';
import { useUnsubscribe, useUnsubscribeState } from '../hooks/queries';

loadLazyTexts();

const route = getRouteApi('/public/unsubscribe/$token');

/**
 * The page the unsubscribe link at the foot of a campaign mail opens (spec 0059 PR 2): no
 * session. Opening it changes nothing, so a mail scanner that follows links unsubscribes no
 * one; the button does, and pressing it again says the same.
 */
export function UnsubscribePage() {
  const { t } = useTranslation();
  const { token } = route.useParams();
  useDocumentTitle('campaigns.unsubscribe.title');
  const state = useUnsubscribeState(token);
  const unsubscribe = useUnsubscribe(token);

  if (state.isPending) {
    return (
      <section aria-busy="true" aria-label={t('campaigns.unsubscribe.loading')} className="flex flex-col gap-3">
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-10 w-40" />
      </section>
    );
  }
  if (state.error || !state.data) {
    return (
      <section>
        <PageHeader title={t('campaigns.unsubscribe.title')} />
        <FormError
          message={
            state.error instanceof UnsubscribeNotFoundError
              ? t('campaigns.unsubscribe.notFound')
              : t('campaigns.unsubscribe.error')
          }
        />
      </section>
    );
  }
  if (state.data.unsubscribed) {
    return (
      <section>
        <PageHeader title={t('campaigns.unsubscribe.title')} />
        <FormStatus>{t('campaigns.unsubscribe.done')}</FormStatus>
      </section>
    );
  }
  return (
    <section className="flex flex-col gap-4">
      <PageHeader title={t('campaigns.unsubscribe.question')} description={t('campaigns.unsubscribe.hint')} />
      {unsubscribe.error ? <FormError message={t('campaigns.unsubscribe.error')} /> : null}
      <div>
        <Button type="button" disabled={unsubscribe.isPending} onClick={() => unsubscribe.mutate()}>
          {unsubscribe.isPending ? t('campaigns.unsubscribe.confirming') : t('campaigns.unsubscribe.confirm')}
        </Button>
      </div>
    </section>
  );
}
