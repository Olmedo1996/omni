import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { Skeleton } from '@omni/ui/components/skeleton';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { PrivacyReviewRunningError } from '../../domain/errors';
import { REVIEW_STAGES, reviewStep } from '../../domain/privacy';
import { useHistoryReview, useStartHistoryReview } from '../hooks/queries';

loadLazyTexts();

/**
 * Datos sensibles → Revisar el historial (spec 0066 §4.6): hides with the rules on now what
 * omni stored before, after a confirmation, and shows how far it went.
 */
export function HistoryReviewSection() {
  const { t } = useTranslation();
  const review = useHistoryReview();
  const start = useStartHistoryReview();
  const r = review.data ?? null;
  const running = r?.status === 'running';
  const steps = REVIEW_STAGES.length - 1;
  return (
    <SectionCard title={t('privacy.review.title')} description={t('privacy.review.description')}>
      {review.isPending ? (
        <Skeleton className="h-10 w-full" aria-busy="true" />
      ) : review.isError ? (
        <FormError message={t('privacy.review.loadError')} />
      ) : r ? (
        <div aria-live="polite" className="flex flex-col gap-2 text-sm">
          {running ? (
            <>
              <p>{t('privacy.review.running', { stage: t(`privacy.review.stages.${r.stage}`) })}</p>
              <div
                role="progressbar"
                aria-label={t('privacy.review.progress')}
                aria-valuemin={0}
                aria-valuemax={steps}
                aria-valuenow={reviewStep(r)}
                className="h-2 w-full overflow-hidden rounded-full bg-muted"
              >
                <div
                  className="h-full bg-primary transition-all"
                  style={{ width: `${(reviewStep(r) / steps) * 100}%` }}
                />
              </div>
              <p className="text-muted-foreground">{t('privacy.review.scanned', { count: r.scanned })}</p>
            </>
          ) : r.status === 'done' ? (
            <FormStatus>{t('privacy.review.done', { count: r.changed, other: r.changedOther })}</FormStatus>
          ) : (
            <FormError message={t('privacy.review.failed')} />
          )}
        </div>
      ) : null}
      <div>
        <ConfirmDialog
          trigger={
            <Button type="button" variant="outline" disabled={running || start.isPending || review.isPending}>
              {t('privacy.review.start')}
            </Button>
          }
          title={t('privacy.review.confirmTitle')}
          description={t('privacy.review.confirm')}
          confirmLabel={t('privacy.review.confirmButton')}
          cancelLabel={t('privacy.manual.cancel')}
          onConfirm={() => start.mutate()}
        />
      </div>
      {start.error ? (
        <FormError
          message={
            start.error instanceof PrivacyReviewRunningError
              ? t('privacy.review.alreadyRunning')
              : t('privacy.review.startError')
          }
        />
      ) : null}
    </SectionCard>
  );
}
