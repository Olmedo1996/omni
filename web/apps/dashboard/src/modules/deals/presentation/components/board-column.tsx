import { Button } from '@omni/ui/components/button';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { type DragEvent, type KeyboardEvent, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import type { BoardColumn as Column, Deal } from '../../domain/deal';
import { money } from '../view-models/labels';
import { DealCard } from './deal-card';

/**
 * A column of the board (spec 0060 §9): the stage with its count, total and weighted total, and
 * its cards in order. A card dropped on it lands where the pointer is. The closing columns (won,
 * lost) start folded: a narrow strip with this month's count that still takes cards.
 */
export function BoardColumn({
  column,
  deals,
  currency,
  today,
  folded,
  draggingId,
  focusId,
  setCardRef,
  hasMore,
  loadingMore,
  onMore,
  onToggleFold,
  onOpen,
  onCardKeyDown,
  onDragStart,
  onDragEnd,
  onDrop,
}: {
  column: Column;
  /** The column's cards, the first ones and those loaded after. */
  deals: Deal[];
  currency: string;
  today: string;
  folded: boolean;
  draggingId: string | null;
  focusId: string | null;
  setCardRef: (id: string, el: HTMLButtonElement | null) => void;
  hasMore: boolean;
  loadingMore: boolean;
  onMore: () => void;
  onToggleFold?: () => void;
  onOpen: (d: Deal) => void;
  onCardKeyDown: (d: Deal, e: KeyboardEvent<HTMLButtonElement>) => void;
  onDragStart: (d: Deal) => void;
  onDragEnd: () => void;
  /** A card dropped at `index` of this column (counting it without the card). */
  onDrop: (dealId: string, index: number) => void;
}) {
  const { t, i18n } = useTranslation();
  const list = useRef<HTMLDivElement>(null);
  const [over, setOver] = useState(false);
  const closing = column.stage.kind !== 'open';
  const name = column.stage.name;

  const dropIndex = (e: DragEvent) => {
    const cards = [...(list.current?.querySelectorAll<HTMLElement>('[data-deal-id]') ?? [])].filter(
      (el) => el.dataset.dealId !== draggingId,
    );
    const i = cards.findIndex((el) => {
      const r = el.getBoundingClientRect();
      return e.clientY < r.top + r.height / 2;
    });
    return i < 0 ? cards.length : i;
  };

  const dropHandlers = {
    onDragOver: (e: DragEvent) => {
      if (!draggingId) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = 'move';
      setOver(true);
    },
    onDragLeave: (e: DragEvent) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(false);
    },
    onDrop: (e: DragEvent) => {
      e.preventDefault();
      setOver(false);
      const id = e.dataTransfer.getData('text/plain') || draggingId;
      if (id) onDrop(id, dropIndex(e));
    },
  };

  const count = t('deals.column.count', { count: column.count });
  if (folded) {
    return (
      <section
        aria-label={name}
        data-testid="board-column"
        data-stage-id={column.stage.id}
        {...dropHandlers}
        className={`flex w-12 shrink-0 flex-col items-center gap-2 rounded-xl border bg-muted/40 py-2 ${
          over ? 'ring-2 ring-primary' : ''
        }`}
      >
        <Button
          type="button"
          size="icon-sm"
          variant="ghost"
          onClick={onToggleFold}
          aria-label={t('deals.column.expand', { stage: name })}
        >
          <ChevronLeftIcon aria-hidden="true" />
        </Button>
        <span className="font-medium text-sm [writing-mode:vertical-rl]">{name}</span>
        <span className="text-muted-foreground text-xs tabular-nums">{column.count}</span>
      </section>
    );
  }

  return (
    <section
      aria-label={name}
      data-testid="board-column"
      data-stage-id={column.stage.id}
      {...dropHandlers}
      className={`flex w-72 shrink-0 flex-col rounded-xl border bg-muted/40 ${over ? 'ring-2 ring-primary' : ''}`}
    >
      <header className="flex flex-col gap-0.5 border-b px-3 py-2">
        <div className="flex items-center justify-between gap-2">
          <h2 className="truncate font-medium text-sm">{name}</h2>
          {closing && onToggleFold ? (
            <Button
              type="button"
              size="icon-xs"
              variant="ghost"
              onClick={onToggleFold}
              aria-label={t('deals.column.collapse', { stage: name })}
            >
              <ChevronRightIcon aria-hidden="true" />
            </Button>
          ) : (
            <span className="text-muted-foreground text-xs tabular-nums">
              {t('deals.column.probability', { value: column.stage.probability })}
            </span>
          )}
        </div>
        <p className="text-muted-foreground text-xs tabular-nums">
          {count} · {money(column.amountCents, currency, i18n.language)}
        </p>
        <p className="text-muted-foreground text-xs tabular-nums">
          {closing
            ? t('deals.column.thisMonth')
            : t('deals.column.weighted', { amount: money(column.weightedCents, currency, i18n.language) })}
        </p>
      </header>
      <div ref={list} className="flex min-h-24 flex-1 flex-col gap-2 overflow-y-auto p-2">
        {deals.length === 0 ? (
          <p className="px-1 py-6 text-center text-muted-foreground text-xs">{t('deals.column.empty')}</p>
        ) : (
          deals.map((d) => (
            <DealCard
              key={d.id}
              deal={d}
              currency={currency}
              today={today}
              dragging={draggingId === d.id}
              focusable={focusId === d.id}
              cardRef={(el) => setCardRef(d.id, el)}
              onOpen={() => onOpen(d)}
              onKeyDown={(e) => onCardKeyDown(d, e)}
              onDragStart={() => onDragStart(d)}
              onDragEnd={onDragEnd}
            />
          ))
        )}
        {hasMore ? (
          <Button type="button" variant="ghost" size="sm" onClick={onMore} disabled={loadingMore}>
            {t('deals.column.more')}
          </Button>
        ) : null}
      </div>
    </section>
  );
}
