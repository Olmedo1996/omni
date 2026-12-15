import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import { INBOXES_KEY } from './queries';

const key = (inboxId: string) => [...INBOXES_KEY, 'health', inboxId] as const;

/**
 * Health of an inbox's connection (spec 0023). The realtime event inbox.health_changed makes it
 * stale; the poll covers screens without a live connection and a check that changes nothing.
 */
export function useInboxHealth(inboxId: string, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: key(inboxId),
    queryFn: () => c.webhooks.health(inboxId),
    refetchInterval: (q) => (q.state.data?.checking ? 3_000 : 30_000),
    enabled,
    retry: false,
  });
}

export function useCheckNow(inboxId: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => c.webhooks.checkNow(inboxId),
    onSuccess: () => {
      // The job usually ends within seconds: look again soon, then the poll takes over.
      for (const ms of [1_500, 4_000]) {
        setTimeout(() => void queryClient.invalidateQueries({ queryKey: key(inboxId) }), ms);
      }
    },
  });
}

export function useRotateWebhookToken(inboxId: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => c.webhooks.rotateWebhookToken(inboxId),
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: [...INBOXES_KEY, 'detail', inboxId] }),
        queryClient.invalidateQueries({ queryKey: key(inboxId) }),
      ]),
  });
}
