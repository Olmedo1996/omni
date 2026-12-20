import { useInfiniteQuery, useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { ContactQuery } from '../../domain/contact';

export const CONTACTS_KEY = ['contacts'] as const;

/** Pages of the list; the cursor of one page is the parameter of the next. */
export function useContactList(query: ContactQuery, enabled = true) {
  const c = useContainer();
  return useInfiniteQuery({
    enabled,
    queryKey: [...CONTACTS_KEY, 'list', query],
    queryFn: ({ pageParam }) => c.contacts.list(query, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  });
}

export function useContact(id: string, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONTACTS_KEY, 'detail', id],
    queryFn: () => c.contacts.get(id),
    retry: false,
    enabled,
  });
}

export function useNotes(id: string, enabled: boolean) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CONTACTS_KEY, 'notes', id],
    queryFn: ({ pageParam }) => c.contacts.listNotes(id, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
    enabled,
  });
}

export function useHistory(id: string) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CONTACTS_KEY, 'history', id],
    queryFn: ({ pageParam }) => c.contacts.listHistory(id, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  });
}
