import { Button } from '@omni/ui/components/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { ArrowLeftIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCompanyMembers } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { REPORT_DAYS, type ReportDays, reachedShare } from '../../domain/deal';
import { usePipelineReport, usePipelines } from '../hooks/queries';
import { money } from '../view-models/labels';

loadLazyTexts();

function Tile({ label, value, detail }: { label: string; value: string; detail?: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-1 rounded-lg border bg-card p-3">
      <span className="truncate text-muted-foreground text-xs">{label}</span>
      <span className="font-semibold text-2xl tabular-nums">{value}</span>
      {detail ? <span className="truncate text-muted-foreground text-xs tabular-nums">{detail}</span> : null}
    </div>
  );
}

/**
 * /pipeline/report and /pipeline/$pipelineId/report (spec 0073 §9): how far the deals created in
 * the period got, stage by stage; what was won and lost; why deals were lost; and per owner what
 * they won and have open now.
 */
export function PipelineReportPage() {
  const { t, i18n } = useTranslation();
  useDocumentTitle('deals.report.title');
  const navigate = useNavigate();
  const { pipelineId: param } = useParams({ strict: false }) as { pipelineId?: string };
  const pipelines = usePipelines();
  const list = pipelines.data ?? [];
  const pipeline = list.find((p) => p.id === param) ?? list.find((p) => p.isDefault) ?? list[0];
  const [days, setDays] = useState<ReportDays>(30);
  const report = usePipelineReport(pipeline?.id ?? '', days);
  const members = useCompanyMembers().data ?? [];
  const r = report.data;
  const cur = r?.currency ?? pipeline?.currency ?? 'USD';
  const fmt = (cents: number) => money(cents, cur, i18n.language);
  const ownerName = (id: string | null) =>
    id === null
      ? t('deals.report.noOwner')
      : (members.find((m) => m.userId === id)?.displayName ?? t('deals.report.formerMember'));

  const header = (
    <div className="flex flex-wrap items-end gap-2 border-b px-4 py-3">
      <div className="mr-auto flex min-w-0 flex-col">
        <h1 className="font-semibold text-lg">{t('deals.report.title')}</h1>
        <p className="truncate text-muted-foreground text-sm">{t('deals.report.description')}</p>
      </div>
      {list.length > 1 && pipeline ? (
        <div className="w-48">
          <SelectField
            id="report-pipeline"
            label={t('deals.pipeline')}
            value={pipeline.id}
            onValueChange={(v) =>
              void navigate({ to: '/sales/pipeline/$pipelineId/report', params: { pipelineId: v } })
            }
            options={list.map((p) => ({ value: p.id, label: p.name }))}
          />
        </div>
      ) : null}
      <div className="w-40">
        <SelectField
          id="report-days"
          label={t('deals.report.period')}
          value={String(days)}
          onValueChange={(v) => setDays((REPORT_DAYS.find((d) => String(d) === v) ?? 30) as ReportDays)}
          options={REPORT_DAYS.map((d) => ({ value: String(d), label: t(`deals.report.days_${d}`) }))}
        />
      </div>
      <Button variant="outline" asChild>
        <Link
          to={pipeline ? '/sales/pipeline/$pipelineId' : '/sales/pipeline'}
          params={pipeline ? { pipelineId: pipeline.id } : {}}
        >
          <ArrowLeftIcon aria-hidden="true" />
          {t('deals.report.backToBoard')}
        </Link>
      </Button>
    </div>
  );

  if (pipelines.isError || report.isError) {
    return (
      <div className="flex h-full flex-col">
        {header}
        <div className="p-4">
          <FormError>{t('deals.report.loadError')}</FormError>
        </div>
      </div>
    );
  }
  if (!r) {
    return (
      <div className="flex h-full flex-col">
        {header}
        <div className="grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-20" />
          ))}
        </div>
      </div>
    );
  }

  const nothing = r.created === 0 && r.won === 0 && r.lost === 0;
  const maxReason = Math.max(1, ...r.lostReasons.map((l) => l.count));
  return (
    <div className="flex h-full flex-col overflow-hidden">
      {header}
      <div className="flex-1 space-y-6 overflow-y-auto p-4">
        <section aria-label={t('deals.report.summary')} className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <Tile label={t('deals.report.created')} value={String(r.created)} />
          <Tile label={t('deals.report.won')} value={String(r.won)} detail={fmt(r.wonAmount)} />
          <Tile label={t('deals.report.lost')} value={String(r.lost)} detail={fmt(r.lostAmount)} />
          <Tile
            label={t('deals.report.winRate')}
            value={r.winRate === null ? t('deals.report.none') : `${r.winRate} %`}
            detail={r.won > 0 ? t('deals.report.wonDays', { count: Math.round(r.wonDays) }) : undefined}
          />
        </section>

        {nothing ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t('deals.report.empty')}</EmptyTitle>
              <EmptyDescription>{t('deals.report.emptyHint')}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <>
            <section className="space-y-2">
              <h2 className="font-medium text-sm">{t('deals.report.funnel')}</h2>
              <p className="text-muted-foreground text-xs">{t('deals.report.funnelHint')}</p>
              <ol className="space-y-2">
                {r.stages.map((s) => {
                  const share = reachedShare(s.reached, r.created);
                  return (
                    <li
                      key={s.stageId}
                      className="grid grid-cols-[minmax(6rem,10rem)_1fr_auto] items-center gap-3 text-sm"
                    >
                      <span className="truncate">{s.name}</span>
                      <span className="h-6 rounded bg-muted" aria-hidden="true">
                        <span className="block h-full rounded bg-primary/70" style={{ width: `${share}%` }} />
                      </span>
                      <span className="text-right tabular-nums">
                        {t('deals.report.reached', { count: s.reached, share })}
                        <span className="block text-muted-foreground text-xs">
                          {t('deals.report.openNow', { count: s.openCount, amount: fmt(s.openAmount) })}
                        </span>
                      </span>
                    </li>
                  );
                })}
              </ol>
            </section>

            <div className="grid gap-6 lg:grid-cols-2">
              <section className="space-y-2">
                <h2 className="font-medium text-sm">{t('deals.report.lostReasons')}</h2>
                {r.lostReasons.length === 0 ? (
                  <p className="text-muted-foreground text-sm">{t('deals.report.noLost')}</p>
                ) : (
                  <ul className="space-y-2">
                    {r.lostReasons.map((l) => (
                      <li key={l.reason} className="grid grid-cols-[1fr_auto] items-center gap-3 text-sm">
                        <span className="min-w-0">
                          <span className="block truncate">{l.reason || t('deals.report.noReason')}</span>
                          <span className="mt-1 block h-1.5 rounded bg-muted" aria-hidden="true">
                            <span
                              className="block h-full rounded bg-destructive/70"
                              style={{ width: `${Math.round((l.count * 100) / maxReason)}%` }}
                            />
                          </span>
                        </span>
                        <span className="tabular-nums">{l.count}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </section>

              <section className="space-y-2">
                <h2 className="font-medium text-sm">{t('deals.report.owners')}</h2>
                <table className="w-full text-sm">
                  <thead className="text-muted-foreground text-xs">
                    <tr>
                      <th className="py-1 text-left font-normal">{t('deals.report.owner')}</th>
                      <th className="py-1 text-right font-normal">{t('deals.report.wonColumn')}</th>
                      <th className="py-1 text-right font-normal">{t('deals.report.openColumn')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {r.owners.map((o) => (
                      <tr key={o.ownerId ?? 'none'} className="border-t">
                        <td className="py-1.5">{ownerName(o.ownerId)}</td>
                        <td className="py-1.5 text-right tabular-nums">
                          {o.won} · {fmt(o.wonAmount)}
                        </td>
                        <td className="py-1.5 text-right tabular-nums">
                          {o.open} · {fmt(o.openAmount)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
