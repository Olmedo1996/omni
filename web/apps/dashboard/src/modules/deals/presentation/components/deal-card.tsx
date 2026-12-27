import { CalendarIcon, UserRoundIcon } from 'lucide-react';
import type { KeyboardEvent, Ref } from 'react';
import { useTranslation } from 'react-i18next';

import { type Deal, isOverdue } from '../../domain/deal';
import { dayText, initials, money } from '../view-models/labels';

/**
 * A card of the board (spec 0060 §9): title, contact, value, closing day (red once past) and the
 * owner's initials. It is a button: a click or Enter opens the deal, and it can be dragged.
 */
export function DealCard({
  deal,
  currency,
  today,
  dragging,
  focusable,
  cardRef,
  onOpen,
  onKeyDown,
  onDragStart,
  onDragEnd,
}: {
  deal: Deal;
  currency: string;
  today: string;
  dragging: boolean;
  /** The one card of the board reached with Tab; the arrows reach the others. */
  focusable: boolean;
  cardRef?: Ref<HTMLButtonElement>;
  onOpen: () => void;
  onKeyDown: (e: KeyboardEvent<HTMLButtonElement>) => void;
  onDragStart: () => void;
  onDragEnd: () => void;
}) {
  const { t, i18n } = useTranslation();
  const amount = money(deal.amountCents, currency, i18n.language);
  const overdue = isOverdue(deal, today);
  return (
    <button
      ref={cardRef}
      type="button"
      data-testid="deal-card"
      data-deal-id={deal.id}
      tabIndex={focusable ? 0 : -1}
      draggable
      aria-label={t('deals.card.label', { title: deal.title, contact: deal.contactName, amount })}
      onClick={onOpen}
      onKeyDown={onKeyDown}
      onDragStart={(e) => {
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/plain', deal.id);
        onDragStart();
      }}
      onDragEnd={onDragEnd}
      className={`flex w-full flex-col gap-1.5 rounded-lg border bg-card p-3 text-left text-sm shadow-xs outline-none transition hover:border-foreground/20 focus-visible:ring-3 focus-visible:ring-ring/50 ${
        dragging ? 'opacity-50' : ''
      }`}
    >
      <span className="line-clamp-2 font-medium">{deal.title}</span>
      <span className="truncate text-muted-foreground text-xs">{deal.contactName}</span>
      <span className="flex items-center justify-between gap-2">
        <span className="font-medium tabular-nums">{amount}</span>
        <span
          className="flex size-6 shrink-0 items-center justify-center rounded-full bg-muted text-[10px] font-medium text-muted-foreground"
          title={deal.ownerName || t('deals.card.noOwner')}
        >
          {deal.ownerId ? initials(deal.ownerName) : <UserRoundIcon className="size-3.5" aria-hidden="true" />}
        </span>
      </span>
      {deal.expectedCloseOn ? (
        <span className={`flex items-center gap-1 text-xs ${overdue ? 'text-destructive' : 'text-muted-foreground'}`}>
          <CalendarIcon className="size-3.5" aria-hidden="true" />
          {t(overdue ? 'deals.card.overdue' : 'deals.card.closes', {
            date: dayText(deal.expectedCloseOn, i18n.language),
          })}
        </span>
      ) : null}
    </button>
  );
}
