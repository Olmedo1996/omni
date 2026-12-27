/** A row of figures (spec 0059 §5.7): the number big, its label and an optional share under it. Props only. */
export function StatTiles({ items }: { items: { label: string; value: number; note?: string }[] }) {
  return (
    <dl className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(9rem,1fr))]">
      {items.map((s) => (
        <div key={s.label} className="flex flex-col gap-1 rounded-lg border bg-card p-3">
          <dt className="text-sm text-muted-foreground">{s.label}</dt>
          <dd className="text-2xl font-semibold tabular-nums">{s.value}</dd>
          {s.note ? <dd className="text-xs text-muted-foreground">{s.note}</dd> : null}
        </div>
      ))}
    </dl>
  );
}
