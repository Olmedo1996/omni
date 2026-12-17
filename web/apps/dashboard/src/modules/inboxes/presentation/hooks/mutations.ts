import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { InboxChanges } from '../../domain/inbox';
import { INBOXES_KEY } from './queries';

// Credentials never pass through here: creating and reconnecting use `usePrivateAction`, so no
// mutation (and no variables of it) stays in the TanStack Query cache.

export function useUpdateInbox(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ changes, version }: { changes: InboxChanges; version: number }) =>
      c.inboxes.updateInbox(id, changes, version),
    onSuccess: (saved) => {
      queryClient.setQueryData([...INBOXES_KEY, 'detail', id], saved);
      void queryClient.invalidateQueries({ queryKey: [...INBOXES_KEY, 'list'] });
    },
  });
}

export function useAddMembers(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (userIds: string[]) => c.inboxes.addMembers(id, userIds),
    onSuccess: (members) => queryClient.setQueryData([...INBOXES_KEY, 'members', id], members),
    onSettled: () => queryClient.invalidateQueries({ queryKey: INBOXES_KEY }),
  });
}

export function useRemoveMember(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (userId: string) => c.inboxes.removeMember(id, userId),
    onSettled: () => queryClient.invalidateQueries({ queryKey: INBOXES_KEY }),
  });
}

/** Whether a member receives conversations by themselves (spec 0027). */
export function useUpdateMember(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ userId, autoAssign }: { userId: string; autoAssign: boolean }) =>
      c.inboxes.updateMember(id, userId, autoAssign),
    onSuccess: (members) => queryClient.setQueryData([...INBOXES_KEY, 'members', id], members),
  });
}

export function useDisconnect(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => c.inboxes.disconnect(id),
    onSettled: () => queryClient.invalidateQueries({ queryKey: INBOXES_KEY }),
  });
}

/** Registers the webhook at the provider again (spec 0021); the result shows on the connection. */
export function useRegisterWebhook(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => c.inboxes.registerWebhook(id),
    onSuccess: (saved) => queryClient.setQueryData([...INBOXES_KEY, 'detail', id], saved),
    onSettled: () => queryClient.invalidateQueries({ queryKey: [...INBOXES_KEY, 'list'] }),
  });
}

export function useArchive(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => c.inboxes.archive(id),
    onSettled: () => queryClient.invalidateQueries({ queryKey: INBOXES_KEY }),
  });
}
