import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { ArrowDownIcon, ArrowUpIcon } from 'lucide-react';
import { type ReactNode, useMemo, useState } from 'react';

export interface Column {
  key: string;
  header: string;
  numeric?: boolean;
}

export interface TableRowData {
  id: string;
  cells: ReactNode[];
  /** One sort value per column (null sorts last). */
  sort: (string | number | null)[];
}

export interface ReportTableProps {
  columns: Column[];
  rows: TableRowData[];
  /** The label of a sort button, given the column header. */
  sortLabel: (header: string) => string;
  caption: string;
}

/** A dense table of a report, sortable by any column (spec 0033 §9). */
export function ReportTable({ columns, rows, sortLabel, caption }: ReportTableProps) {
  const [sort, setSort] = useState<{ col: number; desc: boolean }>({ col: 0, desc: false });
  const sorted = useMemo(() => {
    const out = [...rows];
    out.sort((a, b) => {
      const x = a.sort[sort.col];
      const y = b.sort[sort.col];
      if (x === y) return 0;
      if (x === null) return 1;
      if (y === null) return -1;
      const c = typeof x === 'number' && typeof y === 'number' ? x - y : String(x).localeCompare(String(y));
      return sort.desc ? -c : c;
    });
    return out;
  }, [rows, sort]);
  return (
    <Table>
      <caption className="sr-only">{caption}</caption>
      <TableHeader>
        <TableRow>
          {columns.map((c, i) => (
            <TableHead key={c.key} className={c.numeric ? 'text-right' : undefined}>
              <button
                type="button"
                className="inline-flex items-center gap-1"
                aria-label={sortLabel(c.header)}
                onClick={() => setSort((s) => ({ col: i, desc: s.col === i ? !s.desc : c.numeric === true }))}
              >
                {c.header}
                {sort.col === i ? (
                  sort.desc ? (
                    <ArrowDownIcon aria-hidden className="size-3" />
                  ) : (
                    <ArrowUpIcon aria-hidden className="size-3" />
                  )
                ) : null}
              </button>
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {sorted.map((r) => (
          <TableRow key={r.id}>
            {r.cells.map((cell, i) => (
              <TableCell
                key={columns[i]?.key ?? i}
                className={columns[i]?.numeric ? 'text-right tabular-nums' : undefined}
              >
                {cell}
              </TableCell>
            ))}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
