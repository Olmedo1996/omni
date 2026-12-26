import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { ListStatus, NewReminder, ReminderChange } from '../../domain/reminder';

/** Every reminder query hangs from here; the notices' realtime event makes it stale. */
export const REMINDERS_KEY = ['reminders'] as const;

/** The reminders of a conversation that are the person's or that they set. */
export function useConversationReminders(conversationId: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REMINDERS_KEY, 'conversation', conversationId],
    queryFn: () => c.reminders.ofConversation(conversationId),
    staleTime: 30_000,
  });
}

/** "My reminders" in one status, a page at a time. */
export function useMyReminders(status: ListStatus) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...REMINDERS_KEY, 'mine', status],
    queryFn: ({ pageParam }) => c.reminders.mine(status, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  });
}

function useInvalidate() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: REMINDERS_KEY });
}

export function useCreateReminder(conversationId: string) {
  const c = useContainer();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (r: NewReminder) => c.reminders.create(conversationId, r),
    onSuccess: () => void invalidate(),
  });
}

export function useUpdateReminder() {
  const c = useContainer();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (v: { id: string; change: ReminderChange }) => c.reminders.update(v.id, v.change),
    onSettled: () => void invalidate(),
  });
}

export function useDeleteReminder() {
  const c = useContainer();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (id: string) => c.reminders.remove(id),
    onSettled: () => void invalidate(),
  });
}
