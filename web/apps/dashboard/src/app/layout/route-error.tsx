import { Button } from '@omni/ui/components/button';
import { PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { type ErrorComponentProps, useRouter } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

/** A route that could not load (guard, loader or code): never the raw error. */
export function RouteError({ reset }: ErrorComponentProps) {
  const { t } = useTranslation();
  const router = useRouter();
  useDocumentTitle('common.routeError.title');
  return (
    <section role="alert" className="mx-auto w-full max-w-sm px-4 py-16">
      <PageHeader title={t('common.routeError.title')} description={t('common.routeError.body')} />
      <Button
        type="button"
        onClick={() => {
          reset();
          void router.invalidate();
        }}
      >
        {t('common.retry')}
      </Button>
    </section>
  );
}

/** While a route takes long to load. */
export function RoutePending() {
  const { t } = useTranslation();
  return (
    <div role="status" aria-label={t('common.loading')} className="flex w-full flex-col gap-3 p-4">
      <Skeleton className="h-6 w-1/3" />
      <Skeleton className="h-4 w-2/3" />
      <Skeleton className="h-4 w-1/2" />
    </div>
  );
}
