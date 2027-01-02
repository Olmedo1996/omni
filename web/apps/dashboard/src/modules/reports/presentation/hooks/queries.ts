import { keepPreviousData, useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { DayRange, Dimension, Filters, Group, MetricName } from '../../domain/reports';

export const REPORTS_KEY = ['reports'] as const;

// A report is a read: kept for a short while, and a failure is shown with a retry instead of
// retried behind the person's back.
const read = { staleTime: 30_000, gcTime: 120_000, retry: false, placeholderData: keepPreviousData } as const;
// The live numbers refresh every 30 s while the tab is visible (§5.5).
const live = { ...read, staleTime: 0, refetchInterval: 30_000, refetchIntervalInBackground: false } as const;

export function useLive(teamId: string | undefined, inboxId: string | undefined, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'live', teamId, inboxId],
    queryFn: () => c.reports.live(teamId, inboxId),
    enabled,
    ...live,
  });
}

export function useLiveAgents(teamId: string | undefined, inboxId: string | undefined, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'live-agents', teamId, inboxId],
    queryFn: () => c.reports.liveAgents(teamId, inboxId),
    enabled,
    ...live,
  });
}

export function useLiveTeams(inboxId: string | undefined, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'live-teams', inboxId],
    queryFn: () => c.reports.liveTeams(inboxId),
    enabled,
    ...live,
  });
}

export function useSummary(range: DayRange | null, f: Filters) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'summary', range, f],
    queryFn: () => c.reports.summary(range as DayRange, f),
    enabled: range !== null,
    ...read,
  });
}

export function useSeries(range: DayRange | null, f: Filters, metric: MetricName, group: Group) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'series', range, f, metric, group],
    queryFn: () => c.reports.series(range as DayRange, f, metric, group),
    enabled: range !== null,
    ...read,
  });
}

export function useTable(dimension: Dimension, range: DayRange | null, business: boolean, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'table', dimension, range, business],
    queryFn: () => c.reports.table(dimension, range as DayRange, business),
    enabled: enabled && range !== null,
    ...read,
  });
}

export function useMe(range: DayRange | null, business: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'me', range, business],
    queryFn: () => c.reports.me(range as DayRange, business),
    enabled: range !== null,
    ...read,
  });
}

export function useToneReport(range: DayRange | null, teamId: string | undefined, inboxId: string | undefined) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'tone', range, teamId, inboxId],
    queryFn: () => c.reports.tone(range as DayRange, teamId, inboxId),
    enabled: range !== null,
    ...read,
  });
}

export function useAssistantReport(range: DayRange | null, teamId: string | undefined, inboxId: string | undefined) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPORTS_KEY, 'assistant', range, teamId, inboxId],
    queryFn: () => c.reports.assistant(range as DayRange, teamId, inboxId),
    enabled: range !== null,
    ...read,
  });
}
