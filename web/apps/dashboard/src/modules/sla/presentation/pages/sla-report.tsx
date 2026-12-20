import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import { DownloadIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';

import { type DayRange, hitRate, type ReportFilters, toCSV } from '../../domain/sla';
import { usePolicies, useSlaReport } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';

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
 * The SLA tab of the reports (spec 0034 §9): the hit rate of the finished SLAs, the misses and
 * the conversations with an SLA in the range, by policy, and the latest misses with a CSV.
 */
export function SlaReport({ range, filters }: { range: DayRange | null; filters: Omit<ReportFilters, 'policyId'> }) {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const date = useDateText();
  const [policy, setPolicy] = useState(ANY);
  const policies = usePolicies(true).data ?? [];
  const report = useSlaReport(range, { ...filters, policyId: policy === ANY ? undefined : policy });
  const pct = new Intl.NumberFormat(i18n.language, { style: 'percent', maximumFractionDigits: 1 });
  const nums = new Intl.NumberFormat(i18n.language);

  const download = () => {
    if (!report.data || !range) return;
    const csv = toCSV(
      [
        t('sla.report.when'),
        t('sla.report.conversation'),
        t('sla.report.contact'),
        t('sla.report.target'),
        t('sla.report.policy'),
        t('sla.report.late'),
      ],
      report.data.items.map((m) => [
        m.missedAt.toISOString(),
        m.conversationNumber,
        m.contactName,
        t(`sla.targets.${m.kind}`),
        m.policyName,
        m.dueAt.toISOString(),
      ]),
    );
    const blob = new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `sla_${range.from}_${range.to}.csv`;
    document.body.append(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  return (
    <section className="flex flex-col gap-4" aria-label={t('sla.report.tab')}>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex flex-col gap-1 text-sm" htmlFor="sla-report-policy">
          {t('sla.report.policy')}
          <select
            id="sla-report-policy"
            className="h-9 rounded-md border bg-background px-2"
            value={policy}
            onChange={(e) => setPolicy(e.target.value)}
          >
            <option value={ANY}>{t('sla.report.any')}</option>
            {policies.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="ml-auto"
          disabled={!report.data}
          onClick={download}
        >
          <DownloadIcon aria-hidden="true" />
          {t('sla.report.download')}
        </Button>
      </div>
      {report.isPending ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4" aria-busy="true">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-24" />
          ))}
        </div>
      ) : report.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {translate(errorMessage(report.error))}
          <Button type="button" size="sm" variant="outline" onClick={() => void report.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : (
        <>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <Card
              label={t('sla.report.hitRate')}
              value={
                hitRate(report.data) === null ? t('sla.report.noValue') : pct.format(hitRate(report.data) as number)
              }
              hint={report.data.cycles === 0 ? t('sla.report.noFinished') : t('sla.report.hitRateHint')}
            />
            <Card label={t('sla.report.misses')} value={nums.format(report.data.misses)} />
            <Card label={t('sla.report.conversations')} value={nums.format(report.data.conversations)} />
            <Card label={t('sla.report.cycles')} value={nums.format(report.data.cycles)} />
          </div>
          {report.data.items.length === 0 ? (
            <p className="text-muted-foreground text-sm">{t('sla.report.empty')}</p>
          ) : (
            <>
              <Table>
                <TableCaption className="text-left">{t('sla.report.latest')}</TableCaption>
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">{t('sla.report.when')}</TableHead>
                    <TableHead scope="col">{t('sla.report.conversation')}</TableHead>
                    <TableHead scope="col">{t('sla.report.contact')}</TableHead>
                    <TableHead scope="col">{t('sla.report.target')}</TableHead>
                    <TableHead scope="col">{t('sla.report.policy')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {report.data.items.map((m) => (
                    <TableRow key={`${m.conversationId}-${m.kind}-${m.missedAt.toISOString()}`}>
                      <TableCell className="text-muted-foreground">{date(m.missedAt)}</TableCell>
                      <TableCell>
                        <Link
                          to="/c/$conversationId"
                          params={{ conversationId: m.conversationId }}
                          className="underline-offset-4 hover:underline"
                        >
                          #{m.conversationNumber}
                        </Link>
                      </TableCell>
                      <TableCell>{m.contactName}</TableCell>
                      <TableCell>{t(`sla.targets.${m.kind}`)}</TableCell>
                      <TableCell>{m.policyName}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              {report.data.misses > report.data.items.length ? (
                <p className="text-muted-foreground text-xs">
                  {t('sla.report.more', { shown: report.data.items.length, total: report.data.misses })}
                </p>
              ) : null}
            </>
          )}
        </>
      )}
    </section>
  );
}
