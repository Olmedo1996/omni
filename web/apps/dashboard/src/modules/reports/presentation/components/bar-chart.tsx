export interface Bar {
  key: string;
  label: string;
  value: number | null;
  /** The value as text, for the tooltip and screen readers. */
  text: string;
}

export interface BarChartProps {
  bars: Bar[];
  label: string;
}

const H = 160;
const GAP = 4;

/**
 * Bars of a series in plain SVG (spec 0033 §9: no chart library). Every bar has its value as a
 * title and the chart lists the values for screen readers.
 */
export function BarChart({ bars, label }: BarChartProps) {
  const max = Math.max(1, ...bars.map((b) => b.value ?? 0));
  const width = Math.max(bars.length * 24, 240);
  const w = Math.max(2, width / Math.max(bars.length, 1) - GAP);
  const every = Math.max(1, Math.ceil(bars.length / 8));
  return (
    <figure className="flex flex-col gap-2">
      <svg
        role="img"
        aria-label={label}
        viewBox={`0 0 ${width} ${H + 20}`}
        className="h-48 w-full overflow-visible"
        preserveAspectRatio="none"
      >
        <line x1={0} x2={width} y1={H} y2={H} className="stroke-border" />
        {bars.map((b, i) => {
          const h = b.value ? Math.max(2, (b.value / max) * (H - 8)) : 0;
          const x = i * (w + GAP);
          return (
            <g key={b.key}>
              <rect x={x} y={H - h} width={w} height={h} rx={2} className="fill-primary/80">
                <title>{`${b.label}: ${b.text}`}</title>
              </rect>
              {i % every === 0 ? (
                <text x={x + w / 2} y={H + 14} textAnchor="middle" className="fill-muted-foreground text-[10px]">
                  {b.label}
                </text>
              ) : null}
            </g>
          );
        })}
      </svg>
      <figcaption className="sr-only">
        <ul>
          {bars.map((b) => (
            <li key={b.key}>{`${b.label}: ${b.text}`}</li>
          ))}
        </ul>
      </figcaption>
    </figure>
  );
}
