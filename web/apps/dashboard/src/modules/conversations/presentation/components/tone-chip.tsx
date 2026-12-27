import { FlameIcon, FrownIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { cx } from '../view-models/classes';

/**
 * The customer's tone in the list (spec 0058 §9): «Urgente» in red, «Molesto» in amber, with
 * the AI's reason in the tooltip and for a screen reader. Calm or happy customers show nothing.
 */
export function ToneChip({ mark, reason }: { mark: 'urgent' | 'upset'; reason: string }) {
  const { t } = useTranslation();
  const label = t(`ai.tone.chip.${mark}`);
  const long = reason ? t('ai.tone.chip.long', { label, reason }) : label;
  const Icon = mark === 'urgent' ? FlameIcon : FrownIcon;
  return (
    <span
      title={long}
      data-testid="tone-chip"
      className={cx(
        'inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 text-xs',
        mark === 'urgent'
          ? 'border-destructive/40 bg-destructive/10 text-destructive'
          : 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400',
      )}
    >
      <Icon aria-hidden="true" className="size-3" />
      <span aria-hidden="true">{label}</span>
      <span className="sr-only">{long}</span>
    </span>
  );
}
