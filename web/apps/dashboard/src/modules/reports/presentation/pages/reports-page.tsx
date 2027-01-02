import { Button } from '@omni/ui/components/button';
import { Tab as TabButton, TabList } from '@omni/ui/components/tabs';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { DownloadIcon } from 'lucide-react';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { CsatReport } from '@/modules/csat';
import { useInboxes } from '@/modules/inboxes';
import { SlaReport } from '@/modules/sla';
import { useTeams } from '@/modules/teams';
import { useCompanyMembers, useCompanySettings } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import {
  cardOf,
  type DayRange,
  type Dimension,
  defaultGroup,
  type Filters,
  type Group,
  groupsFor,
  isTime,
  METRICS,
  type MetricName,
  PRESETS,
  type Preset,
  presetRange,
  type Table as ReportTableData,
  toCSV,
  todayIn,
} from '../../domain/reports';
import { AssistantReportView } from '../components/assistant-report';
import { BarChart } from '../components/bar-chart';
import { FilterSelect } from '../components/filter-select';
import { LiveStrip } from '../components/live-strip';
import { MetricCard } from '../components/metric-card';
import { ReportState } from '../components/report-state';
import { ReportTable } from '../components/report-table';
import { ToneReportView } from '../components/tone-report';
import {
  useAssistantReport,
  useLive,
  useLiveAgents,
  useLiveTeams,
  useSeries,
  useSummary,
  useTable,
  useToneReport,
} from '../hooks/queries';
import { presetOf, type ReportParams, type Tab } from '../routes';
import { downloadText } from '../view-models/download';
import { errorText } from '../view-models/errors';
import { formatAgo, formatDay, formatDuration } from '../view-models/format';
import { cardsOf, csvName, metricHeader, rowName, tableCSV, valueText } from '../view-models/metrics';

loadLazyTexts();

const ANY = 'any';
const TABS: Tab[] = ['summary', 'agents', 'teams', 'inboxes', 'sla', 'csat', 'assistant', 'tone'];

/** The reports screen (spec 0033 §9): live numbers, a range's metrics and tables by dimension. */
export function ReportsPage() {
  const { t, i18n } = useTranslation();
  const params = useSearch({ strict: false }) as ReportParams;
  const navigate = useNavigate();
  const settings = useCompanySettings().data;
  const zone = settings?.timeZone ?? 'UTC';
  const preset: Preset = presetOf(params.range);
  const tab: Tab = params.tab ?? 'summary';
  const range = useMemo(() => (settings ? presetRange(preset, todayIn(zone)) : null), [settings, preset, zone]);
  const days = Number(preset);
  const allowed = groupsFor(days);
  const group: Group = params.group && allowed.includes(params.group) ? params.group : defaultGroup(days);
  const metric: MetricName = params.metric ?? 'conversations_created';
  const filters: Filters = useMemo(
    () => ({ agentId: params.agent, teamId: params.team, inboxId: params.inbox, business: params.bh === true }),
    [params.agent, params.team, params.inbox, params.bh],
  );

  const set = (patch: Partial<ReportParams>) =>
    void navigate({ to: '/reports', search: (s: ReportParams) => ({ ...s, ...patch }), replace: true });

  const inboxes = useInboxes(true).data ?? [];
  const teams = useTeams().data ?? [];
  const members = useCompanyMembers().data ?? [];

  const summaryTab = tab === 'summary';
  // The SLA tab (spec 0034) takes the inbox, team and agent filters, not business hours.
  // The satisfaction tab (spec 0042) takes the same filters as the SLA one.
  const slaTab = tab === 'sla' || tab === 'csat';
  // The AI assistant tab (spec 0048) takes the inbox and team filters: the assistant is nobody's.
  // The customer tone tab (spec 0076) takes the same filters.
  const assistantTab = tab === 'assistant' || tab === 'tone';
  const live = useLive(filters.teamId, filters.inboxId, summaryTab);
  const summary = useSummary(summaryTab ? range : null, filters);
  const series = useSeries(summaryTab ? range : null, filters, metric, group);

  const updatedAt = summary.data?.updatedAt ?? null;

  return (
    <div className="flex w-full flex-col gap-4 p-4 sm:p-6">
      <header className="flex flex-wrap items-end justify-between gap-2">
        <div className="flex flex-col gap-1">
          <h1 className="font-semibold text-xl">{t('reports.title')}</h1>
          {summaryTab ? (
            <p className="text-muted-foreground text-xs">
              {updatedAt ? t('reports.updated', { when: formatAgo(updatedAt, i18n.language) }) : t('reports.notYet')}
            </p>
          ) : null}
        </div>
        <Link to="/reports/me" className="text-primary text-sm underline-offset-4 hover:underline">
          {t('reports.me.link')}
        </Link>
      </header>

      <TabList label={t('reports.title')}>
        {TABS.map((k) => (
          <TabButton key={k} selected={tab === k} onSelect={() => set({ tab: k === 'summary' ? undefined : k })}>
            {t(`reports.tabs.${k}`)}
          </TabButton>
        ))}
      </TabList>

      <div className="flex flex-wrap items-end gap-3">
        <FilterSelect
          id="report-range"
          label={t('reports.range.label')}
          value={preset}
          options={PRESETS.map((p) => ({ value: p, label: t(`reports.range.preset_${p}`) }))}
          onChange={(v) => set({ range: v === '30' ? undefined : Number(v), group: undefined })}
        />
        {summaryTab ? (
          <FilterSelect
            id="report-group"
            label={t('reports.group.label')}
            value={group}
            options={allowed.map((g) => ({ value: g, label: t(`reports.group.${g}`) }))}
            onChange={(v) => set({ group: v as Group })}
          />
        ) : null}
        {summaryTab || slaTab || assistantTab ? (
          <>
            <FilterSelect
              id="report-inbox"
              label={t('reports.filter.inbox')}
              value={params.inbox ?? ANY}
              options={[
                { value: ANY, label: t('reports.filter.any') },
                ...inboxes.map((i) => ({
                  value: i.id,
                  label: i.archived ? `${i.name} (${t('reports.archived')})` : i.name,
                })),
              ]}
              onChange={(v) => set({ inbox: v === ANY ? undefined : v })}
            />
            <FilterSelect
              id="report-team"
              label={t('reports.filter.team')}
              value={params.team ?? ANY}
              options={[
                { value: ANY, label: t('reports.filter.any') },
                ...teams.map((x) => ({ value: x.id, label: x.name })),
              ]}
              onChange={(v) => set({ team: v === ANY ? undefined : v })}
            />
            {assistantTab ? null : (
              <FilterSelect
                id="report-agent"
                label={t('reports.filter.agent')}
                value={params.agent ?? ANY}
                options={[
                  { value: ANY, label: t('reports.filter.anyAgent') },
                  ...members.map((m) => ({ value: m.userId, label: m.displayName })),
                ]}
                onChange={(v) => set({ agent: v === ANY ? undefined : v })}
              />
            )}
          </>
        ) : null}
        {slaTab || assistantTab ? null : (
          <label className="flex items-center gap-2 pb-1 text-sm" title={t('reports.filter.businessHint')}>
            <input
              type="checkbox"
              className="size-4 accent-primary"
              checked={filters.business}
              onChange={(e) => set({ bh: e.target.checked ? true : undefined })}
            />
            {t('reports.filter.business')}
          </label>
        )}
      </div>

      {summaryTab ? (
        <>
          <LiveStrip
            title={t('reports.live.title')}
            empty={t('reports.noValue')}
            items={[
              { key: 'open', label: t('reports.live.open'), value: live.data?.open ?? null },
              {
                key: 'unattended',
                label: t('reports.live.unattended'),
                value: live.data?.unattended ?? null,
                hint: t('reports.live.unattendedHint'),
              },
              { key: 'unassigned', label: t('reports.live.unassigned'), value: live.data?.unassigned ?? null },
              { key: 'pending', label: t('reports.live.pending'), value: live.data?.pending ?? null },
              { key: 'snoozed', label: t('reports.live.snoozed'), value: live.data?.snoozed ?? null },
            ]}
          />
          <ReportState
            loading={summary.isPending}
            loadingLabel={t('reports.loading')}
            error={errorText(summary.error, t)}
            retryLabel={t('reports.retry')}
            onRetry={() => void summary.refetch()}
          />
          {summary.data ? (
            <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
              {cardsOf(summary.data, t, i18n.language).map(({ metric: m, ...card }) => (
                <MetricCard
                  key={m}
                  {...card}
                  selected={m === metric}
                  onSelect={() => set({ metric: m === 'conversations_created' ? undefined : m })}
                />
              ))}
            </div>
          ) : null}
          <section className="flex flex-col gap-2 rounded-lg border p-3">
            <div className="flex items-center justify-between gap-2">
              <h2 className="font-medium text-sm">{t(`reports.metric.${metric}`)}</h2>
              {series.data && range ? (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() =>
                    downloadText(
                      csvName(metric, range),
                      toCSV(
                        [t('reports.column.date'), metricHeader(metric, t)],
                        series.data.points.map((p) => [p.start, isTime(metric) ? p.average : p.count]),
                      ),
                    )
                  }
                >
                  <DownloadIcon aria-hidden />
                  {t('reports.csv')}
                </Button>
              ) : null}
            </div>
            <ReportState
              loading={series.isPending}
              loadingLabel={t('reports.loading')}
              error={errorText(series.error, t)}
              retryLabel={t('reports.retry')}
              onRetry={() => void series.refetch()}
              rows={1}
            />
            {series.data ? (
              series.data.points.every((p) => p.count === 0) ? (
                <p className="py-8 text-center text-muted-foreground text-sm">{t('reports.empty')}</p>
              ) : (
                <BarChart
                  label={t('reports.chart', { metric: t(`reports.metric.${metric}`) })}
                  bars={series.data.points.map((p) => {
                    const value = isTime(metric) ? p.average : p.count;
                    return {
                      key: p.start,
                      label: formatDay(p.start, i18n.language),
                      value,
                      text: isTime(metric) ? formatDuration(value, t) : String(p.count),
                    };
                  })}
                />
              )
            ) : null}
          </section>
        </>
      ) : tab === 'tone' ? (
        <ToneTab range={range} teamId={filters.teamId} inboxId={filters.inboxId} />
      ) : assistantTab ? (
        <AssistantTab range={range} teamId={filters.teamId} inboxId={filters.inboxId} />
      ) : tab === 'csat' ? (
        <CsatReport
          range={range}
          filters={{ inboxId: filters.inboxId, teamId: filters.teamId, agentId: filters.agentId }}
          agentName={(id) => members.find((m) => m.userId === id)?.displayName}
        />
      ) : slaTab ? (
        <SlaReport
          range={range}
          filters={{ inboxId: filters.inboxId, teamId: filters.teamId, agentId: filters.agentId }}
        />
      ) : (
        <DimensionTab dimension={tab as Dimension} range={range} business={filters.business} />
      )}
    </div>
  );
}

/** The customer tone tab (spec 0076), with its loading and failure. */
function ToneTab({
  range,
  teamId,
  inboxId,
}: {
  range: DayRange | null;
  teamId: string | undefined;
  inboxId: string | undefined;
}) {
  const { t } = useTranslation();
  const report = useToneReport(range, teamId, inboxId);
  return (
    <>
      <ReportState
        loading={report.isPending}
        loadingLabel={t('reports.loading')}
        error={errorText(report.error, t)}
        retryLabel={t('reports.retry')}
        onRetry={() => void report.refetch()}
      />
      {report.data ? <ToneReportView report={report.data} /> : null}
    </>
  );
}

/** The AI assistant tab (spec 0048 §9), with its loading and failure. */
function AssistantTab({
  range,
  teamId,
  inboxId,
}: {
  range: DayRange | null;
  teamId: string | undefined;
  inboxId: string | undefined;
}) {
  const { t } = useTranslation();
  const report = useAssistantReport(range, teamId, inboxId);
  return (
    <>
      <ReportState
        loading={report.isPending}
        loadingLabel={t('reports.loading')}
        error={errorText(report.error, t)}
        retryLabel={t('reports.retry')}
        onRetry={() => void report.refetch()}
      />
      {report.data ? <AssistantReportView report={report.data} /> : null}
    </>
  );
}

/** A tab of agents, teams or inboxes: who is busy now, then the range's numbers per row. */
function DimensionTab({
  dimension,
  range,
  business,
}: {
  dimension: Dimension;
  range: DayRange | null;
  business: boolean;
}) {
  const { t, i18n } = useTranslation();
  const table = useTable(dimension, range, business, true);
  const agents = useLiveAgents(undefined, undefined, dimension === 'agents');
  const teams = useLiveTeams(undefined, dimension === 'teams');
  const sortLabel = (header: string) => t('reports.sortBy', { column: header });

  return (
    <div className="flex flex-col gap-4">
      {dimension === 'agents' && agents.data ? (
        <section className="flex flex-col gap-2">
          <h2 className="font-medium text-sm">{t('reports.live.agents')}</h2>
          <div className="overflow-x-auto rounded-lg border">
            <ReportTable
              caption={t('reports.live.agents')}
              sortLabel={sortLabel}
              columns={[
                { key: 'name', header: t('reports.column.name') },
                { key: 'presence', header: t('reports.column.presence') },
                { key: 'open', header: t('reports.column.open'), numeric: true },
                { key: 'unattended', header: t('reports.column.unattended'), numeric: true },
              ]}
              rows={agents.data.map((a) => ({
                id: a.userId,
                cells: [a.name, t(`reports.live.presence.${a.presence}`), a.open, a.unattended],
                sort: [a.name, a.presence, a.open, a.unattended],
              }))}
            />
          </div>
        </section>
      ) : null}
      {dimension === 'teams' && teams.data ? (
        <section className="flex flex-col gap-2">
          <h2 className="font-medium text-sm">{t('reports.live.teams')}</h2>
          <div className="overflow-x-auto rounded-lg border">
            <ReportTable
              caption={t('reports.live.teams')}
              sortLabel={sortLabel}
              columns={[
                { key: 'name', header: t('reports.column.name') },
                { key: 'open', header: t('reports.column.open'), numeric: true },
                { key: 'unattended', header: t('reports.column.unattended'), numeric: true },
                { key: 'unassigned', header: t('reports.column.unassigned'), numeric: true },
              ]}
              rows={teams.data.map((x) => ({
                id: x.id,
                cells: [x.name, x.open, x.unattended, x.unassigned],
                sort: [x.name, x.open, x.unattended, x.unassigned],
              }))}
            />
          </div>
        </section>
      ) : null}
      <section className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-2">
          <h2 className="font-medium text-sm">{t(`reports.tabs.${dimension}`)}</h2>
          {table.data && range ? (
            <Button
              size="sm"
              variant="outline"
              onClick={() => downloadText(csvName(dimension, range), tableCSV(table.data.rows, t))}
            >
              <DownloadIcon aria-hidden />
              {t('reports.csv')}
            </Button>
          ) : null}
        </div>
        <ReportState
          loading={table.isPending}
          loadingLabel={t('reports.loading')}
          error={errorText(table.error, t)}
          retryLabel={t('reports.retry')}
          onRetry={() => void table.refetch()}
        />
        {table.data ? <RangeTable data={table.data} sortLabel={sortLabel} locale={i18n.language} /> : null}
      </section>
    </div>
  );
}

function RangeTable({
  data,
  sortLabel,
  locale,
}: {
  data: ReportTableData;
  sortLabel: (h: string) => string;
  locale: string;
}) {
  const { t } = useTranslation();
  if (data.rows.length === 0)
    return <p className="py-8 text-center text-muted-foreground text-sm">{t('reports.empty')}</p>;
  return (
    <div className="overflow-x-auto rounded-lg border">
      <ReportTable
        caption={t('reports.title')}
        sortLabel={sortLabel}
        columns={[
          { key: 'name', header: t('reports.column.name') },
          ...METRICS.map((m) => ({ key: m, header: t(`reports.metric.${m}`), numeric: true })),
        ]}
        rows={data.rows.map((r) => ({
          id: r.id,
          cells: [rowName(r, t), ...METRICS.map((m) => valueText(cardOf(r.cards, m), t, locale))],
          sort: [
            r.name,
            ...METRICS.map((m) => {
              const c = cardOf(r.cards, m);
              return c ? (isTime(m) ? c.average : c.count) : null;
            }),
          ],
        }))}
      />
    </div>
  );
}
