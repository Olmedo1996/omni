import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import { ASSIGNMENTS_KEY } from './availability';

/** How often the queue screen reads again: it has no realtime event of its own (spec 0027 §16). */
export const QUEUE_REFRESH_MS = 15_000;

/** The queue of an inbox, for its admins and supervisors (404 for anyone else). */
export function useAssignmentQueue(inboxId: string, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...ASSIGNMENTS_KEY, 'queue', inboxId],
    queryFn: () => c.assignments.getQueue(inboxId),
    enabled: enabled && inboxId !== '',
    refetchInterval: QUEUE_REFRESH_MS,
    retry: false,
  });
}
