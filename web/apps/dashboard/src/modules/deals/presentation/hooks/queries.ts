import {
  keepPreviousData,
  type QueryKey,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { Board, Deal, DealChanges, DealDraft, DealMove, ReportDays, StageDraft } from '../../domain/deal';
import { applyMove } from '../../domain/deal';

/** Every query of the pipeline hangs from here: the deals.changed event makes it stale. */
export const DEALS_KEY = ['deals'] as const;

const boardKey = (pipelineId: string, mine: boolean, q: string) =>
  [...DEALS_KEY, 'board', pipelineId, mine, q] as const;

export function usePipelines(archived = false) {
  const c = useContainer();
  return useQuery({
    queryKey: [...DEALS_KEY, 'pipelines', archived],
    queryFn: () => c.deals.pipelines(archived),
    staleTime: 30_000,
  });
}

export function useBoard(pipelineId: string, mine: boolean, q: string) {
  const c = useContainer();
  return useQuery({
    queryKey: boardKey(pipelineId, mine, q),
    queryFn: () => c.deals.board(pipelineId, mine, q),
    enabled: pipelineId !== '',
    placeholderData: keepPreviousData,
  });
}

/** The report of a pipeline for the last days (spec 0073). */
export function usePipelineReport(pipelineId: string, days: ReportDays) {
  const c = useContainer();
  return useQuery({
    queryKey: [...DEALS_KEY, 'report', pipelineId, days],
    queryFn: () => c.deals.report(pipelineId, days),
    enabled: pipelineId !== '',
    placeholderData: keepPreviousData,
    staleTime: 30_000,
  });
}

/** The cards of a column after the first ones, loaded when the person asks for them. */
export function useStageDeals(stageId: string, mine: boolean, q: string, enabled: boolean) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...DEALS_KEY, 'stage', stageId, mine, q],
    queryFn: ({ pageParam }) => c.deals.stageDeals(stageId, mine, q, pageParam),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled,
  });
}

export function useDeal(id: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...DEALS_KEY, 'detail', id],
    queryFn: () => c.deals.get(id ?? ''),
    enabled: id !== null,
    retry: false,
  });
}

export function useDealEvents(id: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...DEALS_KEY, 'events', id],
    queryFn: () => c.deals.events(id ?? ''),
    enabled: id !== null,
  });
}

/** The deals of a contact (its page) or of a conversation (its panel). */
export function useDealsOf(of: { contactId: string } | { conversationId: string }) {
  const c = useContainer();
  const key = 'contactId' in of ? ['contact', of.contactId] : ['conversation', of.conversationId];
  return useQuery({
    queryKey: [...DEALS_KEY, ...key],
    queryFn: () => ('contactId' in of ? c.deals.ofContact(of.contactId) : c.deals.ofConversation(of.conversationId)),
  });
}

function useRefresh() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: DEALS_KEY });
}

export function useCreateDeal() {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({ mutationFn: (d: DealDraft) => c.deals.create(d), onSuccess: refresh });
}

export function useUpdateDeal() {
  const c = useContainer();
  const qc = useQueryClient();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ deal, changes }: { deal: Deal; changes: DealChanges }) =>
      c.deals.update(deal.id, changes, deal.version),
    onSuccess: (d) => {
      qc.setQueryData([...DEALS_KEY, 'detail', d.id], d);
      void refresh();
    },
  });
}

export function useDeleteDeal() {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({ mutationFn: (d: Deal) => c.deals.remove(d.id, d.version), onSuccess: refresh });
}

export interface MoveVars {
  deal: Deal;
  move: DealMove;
  /** Where the card lands in its new column, for the board shown meanwhile. */
  index: number;
  /** The board's key, when the move comes from the board. */
  board?: QueryKey;
}

/** Moves a card: the board shows it moved at once, and goes back if the server says no. */
export function useMoveDeal() {
  const c = useContainer();
  const qc = useQueryClient();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ deal, move }: MoveVars) => c.deals.move(deal.id, move, deal.version),
    onMutate: async ({ deal, move, index, board }) => {
      if (!board) return { previous: undefined };
      await qc.cancelQueries({ queryKey: board });
      const previous = qc.getQueryData<Board>(board);
      if (previous) qc.setQueryData(board, applyMove(previous, deal.id, move.stageId, index));
      return { previous };
    },
    onError: (_e, { board }, ctx) => {
      if (board && ctx?.previous) qc.setQueryData(board, ctx.previous);
    },
    onSettled: () => void refresh(),
  });
}

export { boardKey };

export function useCreatePipeline() {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ name, currency }: { name: string; currency: string }) => c.deals.createPipeline(name, currency),
    onSuccess: refresh,
  });
}

export function useUpdatePipeline() {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (v: { id: string; name: string; currency: string; archived: boolean; version: number }) =>
      c.deals.updatePipeline(v.id, v.name, v.currency, v.archived, v.version),
    onSuccess: refresh,
  });
}

export function useSetStages() {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (v: { id: string; stages: StageDraft[]; version: number }) =>
      c.deals.setStages(v.id, v.stages, v.version),
    onSuccess: refresh,
  });
}
