import type { TFunction } from 'i18next';

import type { TargetKind, Targets } from '../../domain/sla';

/** «15 min», «8 h», «2 días» for a target's seconds. */
export function durationText(t: TFunction, seconds: number): string {
  const minutes = Math.round(seconds / 60);
  if (minutes < 60 || minutes % 60 !== 0) return t('sla.duration.minutes', { count: minutes });
  const hours = minutes / 60;
  if (hours < 48 || hours % 24 !== 0) return t('sla.duration.hours', { count: hours });
  return t('sla.duration.days', { count: hours / 24 });
}

export const TARGET_FIELDS: { kind: TargetKind; key: keyof Targets; field: string }[] = [
  { kind: 'first_response', key: 'firstResponse', field: 'first_response_seconds' },
  { kind: 'next_response', key: 'nextResponse', field: 'next_response_seconds' },
  { kind: 'resolution', key: 'resolution', field: 'resolution_seconds' },
];

/** «1.ª resp. 15 min · Resol. 8 h»: the targets a policy has. */
export function targetsText(t: TFunction, targets: Targets): string {
  return TARGET_FIELDS.filter((f) => targets[f.key] !== null)
    .map((f) => `${t(`sla.short.${f.kind}`)} ${durationText(t, targets[f.key] as number)}`)
    .join(' · ');
}
