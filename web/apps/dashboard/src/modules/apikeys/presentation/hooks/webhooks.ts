import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { WebhookInput } from '../../domain/webhooks';

export const WEBHOOKS_KEY = ['outgoing-webhooks'] as const;
const deliveriesKey = (id: string) => [...WEBHOOKS_KEY, id, 'deliveries'] as const;

export function useWebhooks() {
  const c = useContainer();
  return useQuery({ queryKey: WEBHOOKS_KEY, queryFn: () => c.outgoingWebhooks.list() });
}

function useWebhookMutation<A, R>(fn: (a: A) => Promise<R>, id?: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: WEBHOOKS_KEY, exact: true });
      if (id) void qc.invalidateQueries({ queryKey: deliveriesKey(id) });
    },
  });
}

export function useCreateWebhook() {
  const c = useContainer();
  return useWebhookMutation((w: WebhookInput) => c.outgoingWebhooks.create(w));
}

export function useUpdateWebhook(id: string) {
  const c = useContainer();
  return useWebhookMutation(
    (a: { version: number; input: WebhookInput }) => c.outgoingWebhooks.update(id, a.version, a.input),
    id,
  );
}

export function useDeleteWebhook() {
  const c = useContainer();
  return useWebhookMutation((id: string) => c.outgoingWebhooks.remove(id));
}

export function useRotateWebhook(id: string) {
  const c = useContainer();
  return useWebhookMutation((version: number) => c.outgoingWebhooks.rotate(id, version), id);
}

export function useResumeWebhook(id: string) {
  const c = useContainer();
  return useWebhookMutation(() => c.outgoingWebhooks.resume(id), id);
}

export function useTestWebhook(id: string) {
  const c = useContainer();
  return useWebhookMutation(() => c.outgoingWebhooks.test(id), id);
}

export function useRedeliver(id: string) {
  const c = useContainer();
  return useWebhookMutation((delivery: string) => c.outgoingWebhooks.redeliver(id, delivery), id);
}

export function useDeliveries(id: string) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: deliveriesKey(id),
    queryFn: ({ pageParam }) => c.outgoingWebhooks.deliveries(id, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next ?? undefined,
  });
}
