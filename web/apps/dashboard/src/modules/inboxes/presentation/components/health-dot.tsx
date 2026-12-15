import { useTranslation } from 'react-i18next';

import type { HealthState } from '../../domain/health';

const COLOR: Record<HealthState, string> = {
  ok: 'bg-emerald-500',
  warning: 'bg-amber-500',
  problem: 'bg-destructive',
  unknown: 'bg-muted-foreground/40',
};

/** A colored dot with the state in words next to it: the color is never the only signal. */
export function HealthDot({ state, compact = false }: { state: HealthState; compact?: boolean }) {
  const { t } = useTranslation();
  const label = t(`inboxHealth.state.${state}`);
  return (
    <span className="inline-flex items-center gap-1.5 text-sm">
      <span aria-hidden="true" className={`size-2 shrink-0 rounded-full ${COLOR[state]}`} />
      <span className={compact ? 'sr-only' : undefined}>
        {compact ? t('inboxHealth.dot', { state: label }) : label}
      </span>
    </span>
  );
}
