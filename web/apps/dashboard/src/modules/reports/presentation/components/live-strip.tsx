export interface LiveItem {
  key: string;
  label: string;
  value: number | null;
  hint?: string;
}

export interface LiveStripProps {
  title: string;
  items: LiveItem[];
  empty: string;
}

/** The numbers of right now, in one row of small boxes (spec 0033 §5.5). */
export function LiveStrip({ title, items, empty }: LiveStripProps) {
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <h2 className="font-medium text-sm">{title}</h2>
      <dl className="grid grid-cols-2 gap-2 sm:grid-cols-5">
        {items.map((i) => (
          <div key={i.key} className="rounded-md border bg-card px-3 py-2" title={i.hint}>
            <dt className="truncate text-muted-foreground text-xs">{i.label}</dt>
            <dd className="font-semibold text-lg tabular-nums">{i.value ?? empty}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
