import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { ScheduleChange, ScheduleToSend } from '../../domain/scheduled';
import { CONVERSATIONS_KEY } from './queries';

/** Spec 0083. The key of a conversation's scheduled messages; a change of the conversation refetches it. */
export const scheduledKey = (id: string) => [...CONVERSATIONS_KEY, 'scheduled', id] as const;

/** A minute is enough to see one go: the conversation's own events refetch it sooner. */
const SCHEDULED_REFRESH = 60_000;

export function useScheduled(id: string) {
  const c = useContainer();
  return useQuery({
    queryKey: scheduledKey(id),
    queryFn: () => c.conversations.scheduled(id),
    refetchInterval: (q) => ((q.state.data?.length ?? 0) > 0 ? SCHEDULED_REFRESH : false),
  });
}

function useRefetch(id: string) {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: scheduledKey(id) });
}

export function useSchedule(id: string) {
  const c = useContainer();
  const refetch = useRefetch(id);
  return useMutation({ mutationFn: (m: ScheduleToSend) => c.conversations.schedule(id, m), onSettled: refetch });
}

export function useUpdateScheduled(id: string) {
  const c = useContainer();
  const refetch = useRefetch(id);
  return useMutation({
    mutationFn: ({ scheduledId, change }: { scheduledId: string; change: ScheduleChange }) =>
      c.conversations.updateScheduled(id, scheduledId, change),
    onSettled: refetch,
  });
}

export function useCancelScheduled(id: string) {
  const c = useContainer();
  const refetch = useRefetch(id);
  return useMutation({
    mutationFn: (scheduledId: string) => c.conversations.cancelScheduled(id, scheduledId),
    onSettled: refetch,
  });
}
