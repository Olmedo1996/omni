import { useVirtualizer } from '@tanstack/react-virtual';
import { type ReactNode, type UIEvent, useEffect, useRef } from 'react';

/**
 * A scrollable list that renders only what is on screen (ADR-0042). Rows have their height
 * measured, so a bubble of any length works; `estimate` is only the first guess.
 * `stickToEnd` keeps the newest row in view (a thread) unless the person scrolled up.
 * `footer` sits after the rows, inside the scroll area.
 * `revealEnd` brings the newest row back into view each time it changes, even after the person
 * scrolled up (the message they just sent).
 * `overlay` sits over the top of the list and does not scroll with it.
 */
export function VirtualList<T>({
  items,
  itemKey,
  estimate,
  render,
  label,
  role,
  stickToEnd = false,
  header,
  footer,
  focusKey,
  revealEnd,
  overlay,
}: {
  items: readonly T[];
  itemKey: (item: T) => string;
  estimate: number;
  render: (item: T) => ReactNode;
  label: string;
  role?: 'log';
  stickToEnd?: boolean;
  header?: ReactNode;
  footer?: ReactNode;
  /** The key of an item to bring to the middle of the view once it is in the list. */
  focusKey?: string;
  revealEnd?: string;
  /** Drawn over the top of the list, from the index of the first row in view (a thread's day, spec 0039). */
  overlay?: (firstIndex: number) => ReactNode;
}) {
  const scroller = useRef<HTMLDivElement>(null);
  const atEnd = useRef(true);
  const v = useVirtualizer({
    count: items.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => estimate,
    overscan: 8,
    getItemKey: (i) => itemKey(items[i] as T),
  });
  const last = items.length - 1;
  const focused = useRef<string | undefined>(undefined);
  const focusIndex = focusKey === undefined ? -1 : items.findIndex((x) => itemKey(x) === focusKey);
  useEffect(() => {
    if (focusIndex >= 0 && focused.current !== focusKey) {
      focused.current = focusKey;
      atEnd.current = false;
      v.scrollToIndex(focusIndex, { align: 'center' });
      return;
    }
    if (stickToEnd && atEnd.current && last >= 0) v.scrollToIndex(last, { align: 'end' });
  }, [stickToEnd, last, v, focusIndex, focusKey]);
  const revealed = useRef(revealEnd);
  useEffect(() => {
    if (revealEnd === revealed.current) return;
    revealed.current = revealEnd;
    if (revealEnd === undefined || last < 0) return;
    atEnd.current = true;
    v.scrollToIndex(last, { align: 'end' });
  }, [revealEnd, last, v]);
  // Rows grow when they are measured (long bubbles, pictures): a thread that opened at its newest
  // message stays there until the person scrolls up, instead of stopping at the first guess.
  const total = v.getTotalSize();
  useEffect(() => {
    const el = scroller.current;
    if (!stickToEnd || !atEnd.current || !el || total === 0) return;
    el.scrollTop = el.scrollHeight;
  }, [stickToEnd, total]);

  const props = {
    ref: scroller,
    className: 'min-h-0 flex-1 overflow-y-auto',
    onScroll: (e: UIEvent<HTMLDivElement>) => {
      const el = e.currentTarget;
      atEnd.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
    },
  };
  const rows = (
    <>
      {header}
      <ul
        aria-label={role === 'log' ? undefined : label}
        className="relative w-full"
        style={{ height: v.getTotalSize() }}
      >
        {v.getVirtualItems().map((row) => {
          const item = items[row.index] as T;
          return (
            <li
              key={row.key}
              ref={v.measureElement}
              data-index={row.index}
              className="absolute top-0 left-0 w-full"
              style={{ transform: `translateY(${row.start}px)` }}
            >
              {render(item)}
            </li>
          );
        })}
      </ul>
      {footer}
    </>
  );
  const list =
    role === 'log' ? (
      <div {...props} role="log" aria-live="polite" aria-label={label}>
        {rows}
      </div>
    ) : (
      <section {...props} aria-label={label}>
        {rows}
      </section>
    );
  if (!overlay) return list;
  const top = overlay(v.range?.startIndex ?? 0);
  return (
    <div className="relative flex min-h-0 flex-1 flex-col">
      {list}
      {top ? (
        <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 top-2 flex justify-center">
          {top}
        </div>
      ) : null}
    </div>
  );
}
