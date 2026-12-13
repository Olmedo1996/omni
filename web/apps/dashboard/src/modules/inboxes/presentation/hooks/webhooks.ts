import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { ReceiptStatus } from '../../domain/webhooks';
import { INBOXES_KEY } from './queries';

const key = (inboxId: string, status: ReceiptStatus | undefined) =>
  [...INBOXES_KEY, 'webhooks', inboxId, status ?? 'all'] as const;

/** Health, counters and receipts of an inbox; "load more" follows the cursor. */
export function useWebhookDiagnostics(inboxId: string, status: ReceiptStatus | undefined) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: key(inboxId, status),
    queryFn: ({ pageParam }) => c.webhooks.diagnostics(inboxId, { status, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    refetchInterval: 15_000,
    retry: false,
  });
}

export function useReplayReceipt(inboxId: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (receiptId: string) => c.webhooks.replay(inboxId, receiptId),
    onSettled: () => queryClient.invalidateQueries({ queryKey: [...INBOXES_KEY, 'webhooks', inboxId] }),
  });
}
