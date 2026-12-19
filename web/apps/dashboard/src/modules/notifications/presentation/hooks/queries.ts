import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { Preferences } from '../../domain/notification';

export const NOTIFICATIONS_KEY = ['notifications'] as const;
export const UNREAD_KEY = [...NOTIFICATIONS_KEY, 'unread-count'] as const;
export const PREFERENCES_KEY = [...NOTIFICATIONS_KEY, 'preferences'] as const;
const listKey = (status: 'unread' | 'all') => [...NOTIFICATIONS_KEY, 'list', status] as const;

/**
 * Unread notices of the active company (spec 0030 §9). The inbox's realtime connection makes it
 * stale on notification.changed; elsewhere a slow poll and the return to the tab keep it fresh.
 */
export function useUnreadCount() {
  const c = useContainer();
  return useQuery({
    queryKey: UNREAD_KEY,
    queryFn: () => c.notifications.countUnread(),
    refetchInterval: 30_000,
    refetchOnWindowFocus: true,
    retry: false,
  });
}

/** One tab of the center, page by page. */
export function useNotices(status: 'unread' | 'all', enabled = true) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: listKey(status),
    queryFn: ({ pageParam }) => c.notifications.list(status, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
    enabled,
    retry: false,
  });
}

/** Read, unread and read-all: every list and the count refetch afterwards. */
export function useNoticeCommands() {
  const c = useContainer();
  const qc = useQueryClient();
  const done = () =>
    qc.invalidateQueries({ queryKey: NOTIFICATIONS_KEY, predicate: (q) => q.queryKey[1] !== 'preferences' });
  const read = useMutation({ mutationFn: (id: string) => c.notifications.markRead(id), onSettled: done });
  const unread = useMutation({ mutationFn: (id: string) => c.notifications.markUnread(id), onSettled: done });
  const readAll = useMutation({ mutationFn: () => c.notifications.markAllRead(), onSettled: done });
  return { read, unread, readAll };
}

export function usePreferences() {
  const c = useContainer();
  return useQuery({ queryKey: PREFERENCES_KEY, queryFn: () => c.notifications.getPreferences(), retry: false });
}

export function useSavePreferences() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (p: Preferences) => c.notifications.putPreferences(p),
    onSuccess: (saved) => qc.setQueryData(PREFERENCES_KEY, saved),
  });
}
