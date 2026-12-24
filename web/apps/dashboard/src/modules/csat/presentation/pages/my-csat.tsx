import { Skeleton } from '@omni/ui/components/skeleton';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { type DayRange, RATINGS, type Rating } from '../../domain/csat';
import { RatingBars } from '../components/rating-bars';
import { useMyCsat } from '../hooks/queries';

loadLazyTexts();

/** «Mi satisfacción» in Mis métricas (spec 0042 §6): the person's own surveys of the range. */
export function MyCsat({ range }: { range: DayRange | null }) {
  const { t, i18n } = useTranslation();
  const mine = useMyCsat(range);
  const pct = new Intl.NumberFormat(i18n.language, { style: 'percent', maximumFractionDigits: 1 });
  const nums = new Intl.NumberFormat(i18n.language);
  const labels = Object.fromEntries(RATINGS.map((r) => [r, t(`csat.ratings.r${r}`)])) as Record<Rating, string>;
  if (mine.isError) return null;
  const d = mine.data;
  return (
    <section aria-labelledby="my-csat-title" className="flex flex-col gap-3">
      <h2 id="my-csat-title" className="font-semibold text-base">
        {t('csat.report.mine')}
      </h2>
      {!d ? (
        <Skeleton className="h-24" />
      ) : (
        <div className="grid gap-3 sm:grid-cols-[14rem_1fr]">
          <div className="flex flex-col gap-1 rounded-lg border p-4">
            <span className="text-muted-foreground text-xs">{t('csat.report.score')}</span>
            <span className="font-semibold text-2xl tabular-nums">
              {d.score === null ? t('csat.report.noData') : pct.format(d.score / 100)}
            </span>
            <span className="text-muted-foreground text-xs">
              {t('csat.report.rateHint', { responses: nums.format(d.responses), sent: nums.format(d.sent) })}
            </span>
          </div>
          <RatingBars title={t('csat.report.distribution')} labels={labels} counts={d.byRating} format={nums.format} />
        </div>
      )}
    </section>
  );
}
