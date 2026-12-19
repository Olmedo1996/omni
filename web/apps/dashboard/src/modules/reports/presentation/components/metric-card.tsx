import { cn } from '@omni/ui/lib/utils';

export interface MetricCardProps {
  label: string;
  value: string;
  /** A second line under the value (the median). */
  detail?: string;
  /** The change against the previous period, and whether it is good. */
  change?: { text: string; good: boolean } | null;
  changeLabel?: string;
  /** What the metric means and the date it counts by. */
  hint: string;
  selected?: boolean;
  onSelect?: () => void;
}

/** One metric of a range: a big number, its change and what it means (spec 0033 §9). */
export function MetricCard({ label, value, detail, change, changeLabel, hint, selected, onSelect }: MetricCardProps) {
  return (
    <button
      type="button"
      onClick={onSelect}
      title={hint}
      aria-pressed={selected}
      className={cn(
        'flex min-w-0 flex-col gap-1 rounded-lg border bg-card p-3 text-left transition-colors hover:bg-accent/40',
        selected && 'border-primary ring-1 ring-primary',
      )}
    >
      <span className="truncate text-muted-foreground text-xs">{label}</span>
      <span className="font-semibold text-2xl tabular-nums">{value}</span>
      {detail ? <span className="text-muted-foreground text-xs tabular-nums">{detail}</span> : null}
      {change ? (
        <span
          className={cn(
            'text-xs tabular-nums',
            change.good ? 'text-emerald-600 dark:text-emerald-400' : 'text-red-600 dark:text-red-400',
          )}
        >
          <span aria-hidden="true">{change.text}</span>
          <span className="sr-only">{changeLabel}</span>
        </span>
      ) : changeLabel ? (
        <span className="text-muted-foreground text-xs">{changeLabel}</span>
      ) : null}
    </button>
  );
}
