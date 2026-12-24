import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import { DownloadIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { type DayRange, RATINGS, type Rating, type ReportFilters, toCSV } from '../../domain/csat';
import { RatingBars } from '../components/rating-bars';
import { useCsatExport, useCsatReport, useCsatResponses } from '../hooks/queries';
import { errorKey } from '../view-models/messages';

loadLazyTexts();

const ANY = 'any';

function Card({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border p-4">
      <span className="text-muted-foreground text-xs">{label}</span>
      <span className="font-semibold text-2xl tabular-nums">{value}</span>
      {hint ? <span className="text-muted-foreground text-xs">{hint}</span> : null}
    </div>
  );
}

/**
 * The «Satisfacción» tab of the reports (spec 0042 §6): the score, the response rate and the
 * distribution of the range's surveys, then their answers, a page at a time, with a CSV.
 */
export function CsatReport({
  range,
  filters,
  agentName,
}: {
  range: DayRange | null;
  filters: ReportFilters;
  /** The name of a member by id, from the page's members. */
  agentName: (id: string) => string | undefined;
}) {
  const { t, i18n } = useTranslation();
  const [rating, setRating] = useState<string>(ANY);
  const picked = rating === ANY ? undefined : (Number(rating) as Rating);
  const report = useCsatReport(range, filters);
  const list = useCsatResponses(range, { ...filters, rating: picked });
  const exporter = useCsatExport();
  const pct = new Intl.NumberFormat(i18n.language, { style: 'percent', maximumFractionDigits: 1 });
  const nums = new Intl.NumberFormat(i18n.language);
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });
  const labels = Object.fromEntries(RATINGS.map((r) => [r, t(`csat.ratings.r${r}`)])) as Record<Rating, string>;

  const download = () => {
    if (!range) return;
    exporter.mutate(
      { range, filters: { ...filters, rating: picked } },
      {
        onSuccess: (items) => {
          const csv = toCSV(
            [
              t('csat.report.date'),
              t('csat.report.conversation'),
              t('csat.report.contact'),
              t('csat.report.agent'),
              t('csat.report.rating'),
              t('csat.report.comment'),
            ],
            items.map((r) => [
              r.respondedAt.toISOString(),
              r.conversationNumber,
              r.contactName,
              r.assigneeId ? (agentName(r.assigneeId) ?? '') : '',
              r.rating,
              r.comment,
            ]),
          );
          const blob = new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' });
          const url = URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = url;
          a.download = `csat_${range.from}_${range.to}.csv`;
          document.body.append(a);
          a.click();
          a.remove();
          URL.revokeObjectURL(url);
        },
      },
    );
  };

  const data = report.data;
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <section className="flex flex-col gap-4" aria-label={t('csat.report.title')}>
      {report.isError ? (
        <p role="alert" className="text-sm">
          {t(errorKey(report.error))}
        </p>
      ) : !data ? (
        <div className="grid gap-3 sm:grid-cols-3">
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
        </div>
      ) : (
        <>
          <div className="grid gap-3 sm:grid-cols-3">
            <Card
              label={t('csat.report.score')}
              value={data.score === null ? t('csat.report.noData') : pct.format(data.score / 100)}
              hint={t('csat.report.scoreHint')}
            />
            <Card label={t('csat.report.responses')} value={nums.format(data.responses)} />
            <Card
              label={t('csat.report.rate')}
              value={data.responseRate === null ? t('csat.report.noData') : pct.format(data.responseRate / 100)}
              hint={t('csat.report.rateHint', { responses: nums.format(data.responses), sent: nums.format(data.sent) })}
            />
          </div>
          <RatingBars
            title={t('csat.report.distribution')}
            labels={labels}
            counts={data.byRating}
            format={nums.format}
          />
        </>
      )}

      <div className="flex flex-wrap items-end justify-between gap-3">
        <label className="flex flex-col gap-1 text-sm" htmlFor="csat-report-rating">
          {t('csat.report.rating')}
          <select
            id="csat-report-rating"
            className="h-9 rounded-md border bg-background px-2 text-sm"
            value={rating}
            onChange={(e) => setRating(e.target.value)}
          >
            <option value={ANY}>{t('csat.report.allRatings')}</option>
            {RATINGS.map((r) => (
              <option key={r} value={r}>{`${r} · ${labels[r]}`}</option>
            ))}
          </select>
        </label>
        <Button variant="outline" onClick={download} disabled={!range || exporter.isPending || rows.length === 0}>
          <DownloadIcon aria-hidden />
          {t('csat.report.csv')}
        </Button>
      </div>

      {list.isError ? (
        <p role="alert" className="text-sm">
          {t('csat.report.loadError')}
        </p>
      ) : list.isPending ? (
        <Skeleton className="h-32" />
      ) : rows.length === 0 ? (
        <p className="py-8 text-center text-muted-foreground text-sm">{t('csat.report.empty')}</p>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('csat.report.list')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead>{t('csat.report.rating')}</TableHead>
              <TableHead>{t('csat.report.contact')}</TableHead>
              <TableHead>{t('csat.report.agent')}</TableHead>
              <TableHead>{t('csat.report.comment')}</TableHead>
              <TableHead>{t('csat.report.date')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => (
              <TableRow key={r.surveyId}>
                <TableCell className="whitespace-nowrap">{`${r.rating} · ${labels[r.rating]}`}</TableCell>
                <TableCell>
                  <Link
                    to="/c/$conversationId"
                    params={{ conversationId: r.conversationId }}
                    className="underline-offset-4 hover:underline"
                  >
                    {r.contactName || t('csat.report.unknownContact')}
                  </Link>
                </TableCell>
                <TableCell>
                  {r.assigneeId ? (agentName(r.assigneeId) ?? t('csat.report.noAgent')) : t('csat.report.noAgent')}
                </TableCell>
                <TableCell className="max-w-sm whitespace-pre-wrap text-sm">
                  {r.comment || <span className="text-muted-foreground">{t('csat.report.noComment')}</span>}
                </TableCell>
                <TableCell className="whitespace-nowrap text-muted-foreground text-xs">
                  {when.format(r.respondedAt)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {list.hasNextPage ? (
        <div>
          <Button variant="outline" onClick={() => void list.fetchNextPage()} disabled={list.isFetchingNextPage}>
            {t('csat.report.more')}
          </Button>
        </div>
      ) : null}
    </section>
  );
}
