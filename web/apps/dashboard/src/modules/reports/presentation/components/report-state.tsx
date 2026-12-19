import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';

export interface ReportStateProps {
  /** Shown while loading. */
  loading: boolean;
  loadingLabel: string;
  /** The error to show, already as text; null when there is none. */
  error: string | null;
  retryLabel: string;
  onRetry: () => void;
  /** Rows of skeleton while loading. */
  rows?: number;
}

/** Loading and failure of one block of a report, with a retry (spec 0033 §9). */
export function ReportState({ loading, loadingLabel, error, retryLabel, onRetry, rows = 3 }: ReportStateProps) {
  if (error) {
    return (
      <div
        role="alert"
        className="flex items-center justify-between gap-2 rounded-md border border-destructive/40 p-3 text-sm"
      >
        <span>{error}</span>
        <Button size="sm" variant="outline" onClick={onRetry}>
          {retryLabel}
        </Button>
      </div>
    );
  }
  if (!loading) return null;
  return (
    <div role="status" aria-busy="true" aria-label={loadingLabel} className="flex flex-col gap-2">
      {Array.from({ length: rows }, (_, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: placeholders without identity
        <Skeleton key={i} className="h-10 w-full" />
      ))}
    </div>
  );
}
