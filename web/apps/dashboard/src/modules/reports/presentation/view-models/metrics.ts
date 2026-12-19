import type { TFunction } from 'i18next';

import {
  type Card,
  cardOf,
  changeOf,
  isTime,
  METRICS,
  type MetricName,
  metricValue,
  type Row,
  type Summary,
  toCSV,
} from '../../domain/reports';
import type { MetricCardProps } from '../components/metric-card';
import { formatChange, formatDuration } from './format';

/** A card's value as text: a count, or the average of a time. */
export function valueText(card: Card | undefined, t: TFunction, locale: string): string {
  const v = metricValue(card);
  if (v === null || !card) return t('reports.noValue');
  return isTime(card.metric) ? formatDuration(v, t) : new Intl.NumberFormat(locale).format(v);
}

/** What a metric means and the date it counts by, for the card's hint. */
export function hintOf(metric: MetricName, card: Card | undefined, t: TFunction): string {
  const counted = card ? t(`reports.countedBy.${card.countedBy}`) : '';
  const def = t(`reports.definition.${metric}`, { defaultValue: '' });
  return [def, counted].filter(Boolean).join(' ');
}

/** The eight cards of a summary, with the change against the previous range (spec 0033 §9). */
export function cardsOf(
  summary: Summary,
  t: TFunction,
  locale: string,
): (Omit<MetricCardProps, 'selected' | 'onSelect'> & { metric: MetricName })[] {
  return METRICS.map((metric) => {
    const now = cardOf(summary.current, metric);
    const before = cardOf(summary.previous, metric);
    const change = changeOf(now, before);
    const text = change ? formatChange(change.ratio, locale) : null;
    return {
      metric,
      label: t(`reports.metric.${metric}`),
      value: valueText(now, t, locale),
      detail:
        isTime(metric) && now?.median != null
          ? t('reports.median', { value: formatDuration(now.median, t) })
          : undefined,
      change: change && text ? { text, good: change.good } : null,
      changeLabel: text ? t('reports.versus', { value: text }) : t('reports.noPrevious'),
      hint: hintOf(metric, now, t),
    };
  });
}

/** A row's name, marked when the person, team or inbox is no longer there. */
export function rowName(row: Row, t: TFunction): string {
  return row.gone ? `${row.name} (${t('reports.gone')})` : row.name;
}

/** The CSV of a table: one line per row, counts and average seconds per metric. */
export function tableCSV(rows: Row[], t: TFunction): string {
  const header = [t('reports.column.name'), ...METRICS.map((m) => metricHeader(m, t))];
  return toCSV(
    header,
    rows.map((r) => [rowName(r, t), ...METRICS.map((m) => metricValue(cardOf(r.cards, m)))]),
  );
}

/** A column of a CSV: times say they are seconds, so a spreadsheet can sum them. */
export function metricHeader(metric: MetricName, t: TFunction): string {
  const name = t(`reports.metric.${metric}`);
  return isTime(metric) ? t('reports.csvSeconds', { metric: name }) : name;
}

/** A file name with what it holds and its days: `omni-agents-2026-11-20-2026-12-19.csv`. */
export function csvName(what: string, range: { from: string; to: string }): string {
  return `omni-${what}-${range.from}-${range.to}.csv`;
}
