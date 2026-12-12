import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

export const INBOXES_KEY = ['inboxes'] as const;

export function useInboxes(includeArchived: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...INBOXES_KEY, 'list', { includeArchived }],
    queryFn: () => c.inboxes.listInboxes(includeArchived),
  });
}

export function useInbox(id: string) {
  const c = useContainer();
  return useQuery({ queryKey: [...INBOXES_KEY, 'detail', id], queryFn: () => c.inboxes.getInbox(id), retry: false });
}

export function useInboxMembers(id: string) {
  const c = useContainer();
  return useQuery({ queryKey: [...INBOXES_KEY, 'members', id], queryFn: () => c.inboxes.listMembers(id) });
}

/** The channels this installation offers. Only admins ask: it is what the wizard and reconnect need. */
export function useProviders(enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...INBOXES_KEY, 'providers'],
    queryFn: () => c.inboxes.listProviders(),
    enabled,
    staleTime: 5 * 60_000,
  });
}
