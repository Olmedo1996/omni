import { TimerIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import type { SlaUrgency } from '../../domain/conversation';
import { cx } from '../view-models/classes';
import { slaDuration } from '../view-models/sla';

const TONE: Record<SlaUrgency['state'], string> = {
  overdue: 'border-destructive/40 bg-destructive/10 text-destructive',
  missed: 'border-destructive/40 bg-destructive/10 text-destructive',
  soon: 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400',
  running: 'border-border text-muted-foreground',
  paused: 'border-border text-muted-foreground',
};

/**
 * The most urgent target of a conversation's SLA (spec 0034 §9): «1.ª resp. 12 min» in amber,
 * «1.ª resp. vencida 3 min» in red, with the whole target named for a screen reader and the
 * tooltip. `now` comes from the parent, which ticks every minute without asking the server.
 */
export function SlaChip({ urgency, now }: { urgency: SlaUrgency; now: Date }) {
  const { t } = useTranslation();
  const short = t(`sla.short.${urgency.kind}`);
  const target = t(`sla.targets.${urgency.kind}`);
  const ms = urgency.dueAt ? Math.abs(urgency.dueAt.getTime() - now.getTime()) : 0;
  const time = slaDuration(t, ms);
  let label: string;
  let long: string;
  switch (urgency.state) {
    case 'overdue':
      label = t('sla.chip.overdue', { target: short, time });
      long = t('sla.chip.overdueLong', { target, time });
      break;
    case 'missed':
      label = t('sla.chip.missed', { target: short });
      long = t('sla.chip.missedLong', { target });
      break;
    case 'paused':
      label = t('sla.chip.paused', { target: short });
      long = t('sla.chip.paused', { target });
      break;
    default:
      label = t('sla.chip.due', { target: short, time });
      long = t('sla.chip.dueLong', { target, time });
  }
  return (
    <span
      title={long}
      className={cx(
        'inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 text-xs tabular-nums',
        TONE[urgency.state],
      )}
    >
      <TimerIcon aria-hidden="true" className="size-3" />
      <span aria-hidden="true">{label}</span>
      <span className="sr-only">{long}</span>
    </span>
  );
}
