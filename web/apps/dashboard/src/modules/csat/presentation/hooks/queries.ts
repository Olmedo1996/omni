import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { DayRange, Rating, ReportFilters, Settings } from '../../domain/csat';
import { VersionConflictError } from '../../domain/errors';

export const CSAT_KEY = ['csat'] as const;

/** The survey of an inbox (spec 0042 §6). */
export function useInboxCsat(inboxId: string) {
  const c = useContainer();
  return useQuery({ queryKey: [...CSAT_KEY, 'inbox', inboxId], queryFn: () => c.csat.settings(inboxId) });
}

/** Saves the survey; on a version conflict reads it again so the form shows the latest. */
export function useSaveInboxCsat(inboxId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  const key = [...CSAT_KEY, 'inbox', inboxId];
  return useMutation({
    mutationFn: (s: Settings) => c.csat.saveSettings(inboxId, s),
    onSuccess: (saved) => qc.setQueryData(key, saved),
    onError: (err) => {
      if (err instanceof VersionConflictError) void qc.invalidateQueries({ queryKey: key });
    },
  });
}

/** The surveys of a conversation, newest first. */
export function useConversationCsat(conversationId: string, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CSAT_KEY, 'conversation', conversationId],
    queryFn: () => c.csat.conversationSurveys(conversationId),
    enabled,
    staleTime: 30_000,
  });
}

export function useCsatReport(range: DayRange | null, filters: ReportFilters) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CSAT_KEY, 'report', range, filters],
    queryFn: () => c.csat.report(range as DayRange, filters),
    enabled: range !== null,
    staleTime: 30_000,
    retry: false,
    placeholderData: keepPreviousData,
  });
}

export function useMyCsat(range: DayRange | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CSAT_KEY, 'me', range],
    queryFn: () => c.csat.myReport(range as DayRange),
    enabled: range !== null,
    staleTime: 30_000,
    retry: false,
  });
}

/** The answers of a range, a page at a time. */
export function useCsatResponses(range: DayRange | null, filters: ReportFilters & { rating?: Rating }) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CSAT_KEY, 'responses', range, filters],
    queryFn: ({ pageParam }) => c.csat.responses(range as DayRange, filters, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled: range !== null,
    staleTime: 30_000,
    retry: false,
  });
}

/** Every answer of a range, for the CSV: follows the cursor up to 10 000 lines. */
export function useCsatExport() {
  const c = useContainer();
  return useMutation({
    mutationFn: async ({ range, filters }: { range: DayRange; filters: ReportFilters & { rating?: Rating } }) => {
      const out = [];
      let cursor: string | undefined;
      do {
        const page = await c.csat.responses(range, filters, cursor, 1000);
        out.push(...page.items);
        cursor = page.nextCursor ?? undefined;
      } while (cursor && out.length < 10_000);
      return out;
    },
  });
}

/** The public page's survey: no session needed. */
export function usePublicSurvey(token: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CSAT_KEY, 'public', token],
    queryFn: () => c.csat.publicSurvey(token),
    retry: false,
  });
}

export function useAnswerSurvey(token: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ rating, comment }: { rating: Rating; comment: string }) => c.csat.answer(token, rating, comment),
    onSuccess: (s) => qc.setQueryData([...CSAT_KEY, 'public', token], s),
  });
}
