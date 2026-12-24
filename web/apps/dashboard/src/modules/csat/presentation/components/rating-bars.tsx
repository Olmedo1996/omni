import { RATINGS, type Rating } from '../../domain/csat';

/** The answers by rating as horizontal bars, 5 on top. Props only. */
export function RatingBars({
  title,
  labels,
  counts,
  format,
}: {
  title: string;
  labels: Record<Rating, string>;
  counts: number[];
  format: (n: number) => string;
}) {
  const max = Math.max(1, ...counts);
  return (
    <figure className="flex flex-col gap-2 rounded-lg border p-4">
      <figcaption className="text-muted-foreground text-xs">{title}</figcaption>
      <ul className="flex flex-col gap-1.5">
        {[...RATINGS].reverse().map((r) => {
          const n = counts[r - 1] ?? 0;
          return (
            <li key={r} className="grid grid-cols-[7rem_1fr_3rem] items-center gap-2 text-sm">
              <span>{`${r} · ${labels[r]}`}</span>
              <span className="h-2.5 overflow-hidden rounded-full bg-muted">
                <span className="block h-full rounded-full bg-primary" style={{ width: `${(n / max) * 100}%` }} />
              </span>
              <span className="text-right tabular-nums">{format(n)}</span>
            </li>
          );
        })}
      </ul>
    </figure>
  );
}
