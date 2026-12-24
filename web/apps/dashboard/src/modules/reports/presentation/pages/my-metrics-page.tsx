import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';

import { MyCsat } from '@/modules/csat';
import { useCompanySettings } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { PRESETS, type Preset, presetRange, todayIn } from '../../domain/reports';
import { FilterSelect } from '../components/filter-select';
import { MetricCard } from '../components/metric-card';
import { ReportState } from '../components/report-state';
import { useMe } from '../hooks/queries';
import { type MeParams, presetOf } from '../routes';
import { errorText } from '../view-models/errors';
import { formatAgo } from '../view-models/format';
import { cardsOf } from '../view-models/metrics';

loadLazyTexts();

/** «Mis métricas» (spec 0033 §3): the same cards as the summary, for the person who asks. */
export function MyMetricsPage() {
  const { t, i18n } = useTranslation();
  const params = useSearch({ strict: false }) as MeParams;
  const navigate = useNavigate();
  const settings = useCompanySettings().data;
  const zone = settings?.timeZone ?? 'UTC';
  const preset: Preset = presetOf(params.range);
  const business = params.bh === true;
  const range = useMemo(() => (settings ? presetRange(preset, todayIn(zone)) : null), [settings, preset, zone]);
  const me = useMe(range, business);
  const canSeeAll = settings?.myRole === 'admin' || settings?.myRole === 'supervisor';

  const set = (patch: Partial<MeParams>) =>
    void navigate({ to: '/reports/me', search: (s: MeParams) => ({ ...s, ...patch }), replace: true });

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-4 p-4">
      <header className="flex flex-wrap items-end justify-between gap-2">
        <div className="flex flex-col gap-1">
          <h1 className="font-semibold text-xl">{t('reports.me.title')}</h1>
          <p className="text-muted-foreground text-sm">{t('reports.me.subtitle')}</p>
          <p className="text-muted-foreground text-xs">
            {me.data?.updatedAt
              ? t('reports.updated', { when: formatAgo(me.data.updatedAt, i18n.language) })
              : t('reports.notYet')}
          </p>
        </div>
        {canSeeAll ? (
          <Link to="/reports" className="text-primary text-sm underline-offset-4 hover:underline">
            {t('reports.title')}
          </Link>
        ) : null}
      </header>
      <div className="flex flex-wrap items-end gap-3">
        <FilterSelect
          id="me-range"
          label={t('reports.range.label')}
          value={preset}
          options={PRESETS.map((p) => ({ value: p, label: t(`reports.range.preset_${p}`) }))}
          onChange={(v) => set({ range: v === '30' ? undefined : Number(v) })}
        />
        <label className="flex items-center gap-2 pb-1 text-sm" title={t('reports.filter.businessHint')}>
          <input
            type="checkbox"
            className="size-4 accent-primary"
            checked={business}
            onChange={(e) => set({ bh: e.target.checked ? true : undefined })}
          />
          {t('reports.filter.business')}
        </label>
      </div>
      <ReportState
        loading={me.isPending}
        loadingLabel={t('reports.loading')}
        error={errorText(me.error, t)}
        retryLabel={t('reports.retry')}
        onRetry={() => void me.refetch()}
      />
      {me.data ? (
        <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
          {cardsOf(me.data, t, i18n.language).map(({ metric, ...card }) => (
            <MetricCard key={metric} {...card} />
          ))}
        </div>
      ) : null}
      <MyCsat range={range} />
    </div>
  );
}
