import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { CallFilter, InboxCallSettings } from '../../domain/calls';

/** Every query of calls hangs from here; a calls.changed event makes it stale. */
export const CALLS_KEY = ['calls'] as const;
const LIVE = [...CALLS_KEY, 'live'] as const;

/** What rings for the person and the call they are in. It is read again on each calls.changed. */
export function useLiveCalls(enabled = true) {
  const c = useContainer();
  // The socket of an open inbox makes it stale at once; this slow poll covers the other pages,
  // and background tabs too, since each read keeps the person present while they are in a call.
  return useQuery({
    queryKey: LIVE,
    queryFn: () => c.calls.live(),
    enabled,
    staleTime: 5_000,
    refetchInterval: 15_000,
    refetchIntervalInBackground: true,
  });
}

function useRefreshLive() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: CALLS_KEY });
}

export function useAcceptCall() {
  const c = useContainer();
  const refresh = useRefreshLive();
  return useMutation({
    mutationFn: ({ id, sdpAnswer }: { id: string; sdpAnswer: string }) => c.calls.accept(id, sdpAnswer),
    onSettled: refresh,
  });
}

export function useRejectCall() {
  const c = useContainer();
  const refresh = useRefreshLive();
  return useMutation({ mutationFn: (id: string) => c.calls.reject(id), onSettled: refresh });
}

export function useEndCall() {
  const c = useContainer();
  const refresh = useRefreshLive();
  return useMutation({ mutationFn: (id: string) => c.calls.end(id), onSettled: refresh });
}

export function useCallPermission(conversationId: string, enabled = true) {
  const c = useContainer();
  // A calls.changed event (the customer answered the request) makes it stale.
  return useQuery({
    queryKey: [...CALLS_KEY, 'permission', conversationId],
    queryFn: () => c.calls.permission(conversationId),
    enabled,
    staleTime: 30_000,
  });
}

export function useRequestCallPermission(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => c.calls.requestPermission(conversationId),
    onSuccess: (p) => qc.setQueryData([...CALLS_KEY, 'permission', conversationId], p),
    onError: () => qc.invalidateQueries({ queryKey: [...CALLS_KEY, 'permission', conversationId] }),
  });
}

export function useStartCall() {
  const c = useContainer();
  const refresh = useRefreshLive();
  return useMutation({
    mutationFn: ({ conversationId, sdpOffer }: { conversationId: string; sdpOffer: string }) =>
      c.calls.start(conversationId, sdpOffer),
    onSettled: refresh,
  });
}

export function useCalls(filter: CallFilter) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CALLS_KEY, 'list', filter],
    queryFn: ({ pageParam }) => c.calls.list(filter, pageParam),
    initialPageParam: '',
    getNextPageParam: (p) => p.nextCursor ?? undefined,
  });
}

export function useInboxCallSettings(inboxId: string) {
  const c = useContainer();
  return useQuery({ queryKey: [...CALLS_KEY, 'settings', inboxId], queryFn: () => c.calls.inboxSettings(inboxId) });
}

export function useSaveInboxCallSettings(inboxId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (s: InboxCallSettings) => c.calls.saveInboxSettings(inboxId, s),
    onSuccess: (s) => qc.setQueryData([...CALLS_KEY, 'settings', inboxId], s),
  });
}

const AVAILABILITY = [...CALLS_KEY, 'availability'] as const;

export function useCallAvailability() {
  const c = useContainer();
  return useQuery({ queryKey: AVAILABILITY, queryFn: () => c.calls.availability(), staleTime: 60_000 });
}

export function useSetCallAvailability() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (accepts: boolean) => c.calls.setAvailability(accepts),
    onSuccess: (on) => qc.setQueryData(AVAILABILITY, on),
  });
}
