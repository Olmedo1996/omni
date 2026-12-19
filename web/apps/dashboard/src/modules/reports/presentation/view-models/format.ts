import type { TFunction } from 'i18next';

import { durationParts } from '../../domain/reports';

/** A duration in seconds as people read it: the two largest units ("2 h 5 min", "45 s"). */
export function formatDuration(seconds: number | null, t: TFunction): string {
  if (seconds === null) return t('reports.noValue');
  const p = durationParts(seconds);
  const parts: string[] = [];
  if (p.days) parts.push(t('reports.duration.d', { value: p.days }));
  if (p.hours) parts.push(t('reports.duration.h', { value: p.hours }));
  if (p.minutes && parts.length < 2) parts.push(t('reports.duration.min', { value: p.minutes }));
  if (parts.length === 0) parts.push(t('reports.duration.s', { value: p.seconds }));
  return parts.slice(0, 2).join(' ');
}

/** A change against the previous period as a signed percentage ("+20 %"). */
export function formatChange(ratio: number, locale: string): string {
  return new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 0,
    signDisplay: 'exceptZero',
  }).format(ratio);
}

/** How long ago a time was ("hace 40 s"), in the language of the page. */
export function formatAgo(iso: string, locale: string, now: Date = new Date()): string {
  const secs = Math.round((new Date(iso).getTime() - now.getTime()) / 1000);
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  const abs = Math.abs(secs);
  if (abs < 60) return rtf.format(secs, 'second');
  if (abs < 3600) return rtf.format(Math.round(secs / 60), 'minute');
  if (abs < 86_400) return rtf.format(Math.round(secs / 3600), 'hour');
  return rtf.format(Math.round(secs / 86_400), 'day');
}

/** A day of a series as a short date ("14 dic."). */
export function formatDay(date: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(
    new Date(`${date}T00:00:00Z`),
  );
}
