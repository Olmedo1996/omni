import { Button } from '@omni/ui/components/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { ChartColumnIcon, PlusIcon, SearchIcon } from 'lucide-react';
import { type KeyboardEvent, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { hasPermission, useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import {
  type Board,
  type BoardColumn as Column,
  type Deal,
  neighboursAt,
  nextStage,
  type Stage,
  today,
} from '../../domain/deal';
import { DealConflictError } from '../../domain/errors';
import { BoardColumn } from '../components/board-column';
import { LostReasonDialog } from '../components/lost-reason-dialog';
import { boardKey, useBoard, useMoveDeal, usePipelines, useStageDeals } from '../hooks/queries';
import { DealFormDialog } from './deal-form-dialog';
import { DealSheet } from './deal-sheet';

loadLazyTexts();

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setV(value), ms);
    return () => clearTimeout(timer);
  }, [value, ms]);
  return v;
}

const isTyping = (target: EventTarget | null) => {
  const el = target as HTMLElement | null;
  return !!el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName));
};

/** A move waiting for the reason of a lost deal. */
interface PendingLoss {
  deal: Deal;
  stage: Stage;
  index: number;
}

/**
 * /pipeline and /pipeline/$pipelineId (spec 0060 §9): the Kanban board of a pipeline. Columns per
 * stage with their totals, cards dragged or moved with the keyboard, «Solo mías», search, and the
 * side panel of a deal. The won and lost columns start folded at the right.
 */
export function PipelinePage() {
  const { t } = useTranslation();
  useDocumentTitle('deals.title');
  const navigate = useNavigate();
  const { pipelineId: param } = useParams({ strict: false }) as { pipelineId?: string };
  const tenant = useActiveTenant().data;
  // Every built-in role reads and writes deals; a custom role says it in its permissions.
  const canWrite = tenant?.permissions ? hasPermission(tenant, 'deals.write') : true;
  const pipelines = usePipelines();
  const list = pipelines.data ?? [];
  const pipeline = list.find((p) => p.id === param) ?? list.find((p) => p.isDefault) ?? list[0];
  const [mine, setMine] = useState(false);
  const [text, setText] = useState('');
  const q = useDebounced(text, 300);
  const key = boardKey(pipeline?.id ?? '', mine, q.trim());
  const board = useBoard(pipeline?.id ?? '', mine, q.trim());
  const move = useMoveDeal();
  const [creating, setCreating] = useState(false);
  const [openId, setOpenId] = useState<string | null>(null);
  const [losing, setLosing] = useState<PendingLoss | null>(null);
  const [said, setSaid] = useState('');

  // N opens «Nueva oportunidad» from anywhere on the page but a field (spec 0060 §9).
  useEffect(() => {
    if (!canWrite) return;
    const onKey = (e: globalThis.KeyboardEvent) => {
      if ((e.key === 'n' || e.key === 'N') && !e.metaKey && !e.ctrlKey && !e.altKey && !isTyping(e.target)) {
        if (document.querySelector('[role="dialog"]')) return;
        e.preventDefault();
        setCreating(true);
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [canWrite]);

  function doMove(deal: Deal, stage: Stage, index: number, column: readonly Deal[], lostReason?: string) {
    if (!canWrite) return;
    if (stage.kind === 'lost' && deal.status !== 'lost' && lostReason === undefined) {
      setLosing({ deal, stage, index });
      return;
    }
    const sameColumn = deal.stageId === stage.id;
    const { beforeId, afterId } = neighboursAt(column, deal.id, index);
    if (sameColumn) {
      const at = column.findIndex((d) => d.id === deal.id);
      if (at === index || at + 1 === index) return;
    }
    move.mutate(
      { deal, move: { stageId: stage.id, beforeId, afterId, lostReason }, index, board: key },
      {
        onSuccess: () =>
          setSaid(
            sameColumn
              ? t('deals.reordered', { title: deal.title, stage: stage.name })
              : t('deals.moved', { title: deal.title, stage: stage.name }),
          ),
      },
    );
  }

  const header = (
    <div className="flex flex-wrap items-end gap-2 border-b px-4 py-3">
      <div className="mr-auto flex min-w-0 flex-col">
        <h1 className="font-semibold text-lg">{t('deals.title')}</h1>
        <p className="truncate text-muted-foreground text-sm">{t('deals.description')}</p>
      </div>
      {list.length > 1 && pipeline ? (
        <div className="w-48">
          <SelectField
            id="pipeline-select"
            label={t('deals.pipeline')}
            value={pipeline.id}
            onValueChange={(v) => void navigate({ to: '/sales/pipeline/$pipelineId', params: { pipelineId: v } })}
            options={list.map((p) => ({ value: p.id, label: p.name }))}
          />
        </div>
      ) : null}
      <label className="relative flex items-center">
        <span className="sr-only">{t('deals.searchLabel')}</span>
        <SearchIcon className="pointer-events-none absolute left-2.5 size-4 text-muted-foreground" aria-hidden="true" />
        <input
          type="search"
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder={t('deals.searchPlaceholder')}
          maxLength={100}
          className="h-9 w-64 rounded-md border bg-transparent pl-8 pr-3 text-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
        />
      </label>
      <Button type="button" variant={mine ? 'secondary' : 'outline'} aria-pressed={mine} onClick={() => setMine(!mine)}>
        {t('deals.mine')}
      </Button>
      <Button variant="outline" asChild>
        <Link
          to={pipeline ? '/sales/pipeline/$pipelineId/report' : '/sales/pipeline/report'}
          params={pipeline ? { pipelineId: pipeline.id } : {}}
        >
          <ChartColumnIcon aria-hidden="true" />
          {t('deals.report.open')}
        </Link>
      </Button>
      {canWrite ? (
        <Button type="button" onClick={() => setCreating(true)} aria-keyshortcuts="N" disabled={!pipeline}>
          <PlusIcon aria-hidden="true" />
          {t('deals.newDeal')}
        </Button>
      ) : null}
    </div>
  );

  return (
    <div className="flex h-full min-h-0 flex-col">
      {header}
      <p className="sr-only" aria-live="polite">
        {said}
      </p>
      {move.error ? (
        <div className="px-4 pt-3">
          <FormError message={move.error instanceof DealConflictError ? t('deals.conflict') : t('deals.moveError')} />
        </div>
      ) : null}
      {pipelines.isError || board.isError ? (
        <div className="p-4">
          <FormError message={t('deals.loadError')} />
        </div>
      ) : !board.data || !pipeline ? (
        <div className="flex gap-3 overflow-hidden p-4" aria-busy="true">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-96 w-72 shrink-0" />
          ))}
        </div>
      ) : (
        <BoardView
          board={board.data}
          mine={mine}
          q={q.trim()}
          onOpen={(d) => setOpenId(d.id)}
          onMove={doMove}
          onNew={canWrite ? () => setCreating(true) : undefined}
          filtered={mine || q.trim() !== ''}
        />
      )}
      {creating && list.length > 0 ? (
        <DealFormDialog
          open={creating}
          onOpenChange={setCreating}
          pipelines={list}
          pipelineId={pipeline?.id}
          onCreated={() => setSaid(t('deals.create.created'))}
        />
      ) : null}
      <DealSheet dealId={openId} pipelines={list} canWrite={canWrite} onClose={() => setOpenId(null)} />
      <LostReasonDialog
        open={losing !== null}
        onOpenChange={(o) => (o ? null : setLosing(null))}
        pending={move.isPending}
        onConfirm={(reason) => {
          if (!losing || !board.data) return;
          const column = board.data.columns.find((c) => c.stage.id === losing.stage.id)?.deals ?? [];
          doMove(losing.deal, losing.stage, losing.index, column, reason);
          setLosing(null);
        }}
      />
    </div>
  );
}

/**
 * The columns of the board with the keyboard: the arrows move the focus between cards and
 * columns, Alt and the arrows move the card (to another stage, or up and down in its column),
 * and Enter opens it. One card is reached with Tab; the others with the arrows.
 */
function BoardView({
  board,
  mine,
  q,
  filtered,
  onOpen,
  onMove,
  onNew,
}: {
  board: Board;
  mine: boolean;
  q: string;
  filtered: boolean;
  onOpen: (d: Deal) => void;
  onMove: (deal: Deal, stage: Stage, index: number, column: readonly Deal[]) => void;
  onNew?: () => void;
}) {
  const { t } = useTranslation();
  const [unfolded, setUnfolded] = useState<Record<string, boolean>>({});
  const [more, setMore] = useState<Record<string, boolean>>({});
  const [dragging, setDragging] = useState<string | null>(null);
  const [focusId, setFocusId] = useState<string | null>(null);
  const [extra, setExtra] = useState<Record<string, Deal[]>>({});
  const refs = useRef(new Map<string, HTMLButtonElement>());
  const wantFocus = useRef<string | null>(null);
  const day = today();
  const stages = board.columns.map((c) => c.stage);

  const folded = (c: Column) => c.stage.kind !== 'open' && !unfolded[c.stage.id];
  const cardsOf = (c: Column) => extra[c.stage.id] ?? c.deals;
  const visible = board.columns.filter((c) => !folded(c));
  const all = visible.flatMap(cardsOf);
  const tabStop = focusId && all.some((d) => d.id === focusId) ? focusId : (all[0]?.id ?? null);

  useEffect(() => {
    const id = wantFocus.current;
    if (!id) return;
    const el = refs.current.get(id);
    if (el) {
      el.focus();
      wantFocus.current = null;
    }
  });

  const focus = (id: string | undefined) => {
    if (!id) return;
    setFocusId(id);
    wantFocus.current = id;
    refs.current.get(id)?.focus();
  };

  function onCardKeyDown(deal: Deal, e: KeyboardEvent<HTMLButtonElement>) {
    const ci = visible.findIndex((c) => c.stage.id === deal.stageId);
    const col = visible[ci];
    if (!col) return;
    const cards = cardsOf(col);
    const i = cards.findIndex((d) => d.id === deal.id);
    if (e.altKey && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) {
      e.preventDefault();
      const to = nextStage(stages, deal.stageId, e.key === 'ArrowLeft' ? -1 : 1);
      const target = board.columns.find((c) => c.stage.id === to?.id);
      if (!to || !target) return;
      wantFocus.current = deal.id;
      setFocusId(deal.id);
      onMove(deal, to, 0, cardsOf(target));
      return;
    }
    if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault();
      const at = e.key === 'ArrowUp' ? i - 1 : i + 2;
      if (at < 0 || at > cards.length) return;
      wantFocus.current = deal.id;
      onMove(deal, col.stage, e.key === 'ArrowUp' ? i - 1 : i + 1, cards);
      return;
    }
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      focus(cards[i + (e.key === 'ArrowDown' ? 1 : -1)]?.id);
    } else if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
      e.preventDefault();
      const dir = e.key === 'ArrowLeft' ? -1 : 1;
      for (let j = ci + dir; j >= 0 && j < visible.length; j += dir) {
        const next = visible[j];
        const there = next ? cardsOf(next) : [];
        if (there.length > 0) {
          focus(there[Math.min(i, there.length - 1)]?.id);
          return;
        }
      }
    }
  }

  const count = board.columns.reduce((n, c) => n + c.count, 0);
  if (count === 0 && !filtered) {
    return (
      <Empty className="m-4">
        <EmptyHeader>
          <EmptyTitle>{t('deals.empty')}</EmptyTitle>
          <EmptyDescription>{t('deals.emptyHint')}</EmptyDescription>
        </EmptyHeader>
        {onNew ? (
          <Button type="button" onClick={onNew}>
            {t('deals.newDeal')}
          </Button>
        ) : null}
      </Empty>
    );
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <p className="sr-only" id="board-hint">
        {t('deals.keyboardHint')}
      </p>
      {count === 0 ? <p className="px-4 pt-3 text-muted-foreground text-sm">{t('deals.noResults')}</p> : null}
      <section
        aria-label={t('deals.boardLabel', { pipeline: board.pipeline.name })}
        aria-describedby="board-hint"
        className="flex min-h-0 flex-1 gap-3 overflow-x-auto p-4"
      >
        {board.columns.map((c) => (
          <ColumnWithMore
            key={c.stage.id}
            column={c}
            mine={mine}
            q={q}
            wantMore={!!more[c.stage.id]}
            onMore={() => setMore((m) => ({ ...m, [c.stage.id]: true }))}
            onLoaded={(deals) => setExtra((x) => ({ ...x, [c.stage.id]: deals }))}
            render={(deals, hasMore, loadingMore, loadMore) => (
              <BoardColumn
                column={c}
                deals={deals}
                currency={board.pipeline.currency}
                today={day}
                folded={folded(c)}
                draggingId={dragging}
                focusId={tabStop}
                setCardRef={(id, el) => {
                  if (el) refs.current.set(id, el);
                  else refs.current.delete(id);
                }}
                hasMore={hasMore}
                loadingMore={loadingMore}
                onMore={loadMore}
                onToggleFold={
                  c.stage.kind === 'open'
                    ? undefined
                    : () => setUnfolded((u) => ({ ...u, [c.stage.id]: !u[c.stage.id] }))
                }
                onOpen={onOpen}
                onCardKeyDown={onCardKeyDown}
                onDragStart={(d) => setDragging(d.id)}
                onDragEnd={() => setDragging(null)}
                onDrop={(id, index) => {
                  setDragging(null);
                  const deal = board.columns.flatMap(cardsOf).find((d) => d.id === id);
                  if (deal) onMove(deal, c.stage, index, deals);
                }}
              />
            )}
          />
        ))}
      </section>
    </div>
  );
}

/** A column with the cards after its first ones, loaded when the person asks for them. */
function ColumnWithMore({
  column,
  mine,
  q,
  wantMore,
  onMore,
  onLoaded,
  render,
}: {
  column: Column;
  mine: boolean;
  q: string;
  wantMore: boolean;
  onMore: () => void;
  onLoaded: (deals: Deal[]) => void;
  render: (deals: Deal[], hasMore: boolean, loadingMore: boolean, loadMore: () => void) => React.ReactNode;
}) {
  const pages = useStageDeals(column.stage.id, mine, q, wantMore);
  const loaded = pages.data?.pages.flatMap((p) => p.items);
  const deals = wantMore && loaded ? loaded : column.deals;
  const key = loaded?.map((d) => `${d.id}:${d.version}`).join(',');
  // The board's keyboard reads the same cards as the column shows.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the list changes when its key does.
  useEffect(() => {
    if (wantMore && loaded) onLoaded(loaded);
  }, [wantMore, key]);
  const hasMore = wantMore ? !!pages.hasNextPage : column.more;
  return render(deals, hasMore, pages.isFetching, () => (wantMore ? void pages.fetchNextPage() : onMore()));
}
