import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { Filters, Page } from '../../domain/search';

export const SEARCH_KEY = ['search'] as const;

// A search is a read of what the person may see right now: it is never cached for long, and a
// failure is shown with a retry instead of retried behind their back (§4).
const fresh = { staleTime: 15_000, gcTime: 60_000, retry: false, placeholderData: keepPreviousData } as const;

/** The first results of each kind, for the "All" tab. */
export function useOverview(q: string, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...SEARCH_KEY, 'overview', q],
    queryFn: () => c.search.overview(q, ['conversations', 'messages', 'contacts']),
    enabled: enabled && q !== '',
    ...fresh,
  });
}

function usePaged<T>(key: readonly unknown[], fetch: (cursor: string | null) => Promise<Page<T>>, enabled: boolean) {
  return useInfiniteQuery({
    queryKey: [...SEARCH_KEY, ...key],
    queryFn: ({ pageParam }) => fetch(pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last: Page<T>) => last.nextCursor,
    enabled,
    ...fresh,
  });
}

export function useMessages(q: string, f: Filters, enabled: boolean) {
  const c = useContainer();
  return usePaged(['messages', q, f], (cur) => c.search.messages(q, f, cur), enabled && q !== '');
}

export function useConversations(q: string, f: Filters, enabled: boolean) {
  const c = useContainer();
  return usePaged(['conversations', q, f], (cur) => c.search.conversations(q, f, cur), enabled && q !== '');
}

export function useContacts(q: string, enabled: boolean) {
  const c = useContainer();
  return usePaged(['contacts', q], (cur) => c.search.contacts(q, cur), enabled && q !== '');
}

/** The first contacts and conversations for the menu's search box (spec 0087), from 2 letters. */
export function useQuickResults(q: string) {
  const c = useContainer();
  const text = q.trim();
  return useQuery({
    queryKey: [...SEARCH_KEY, 'quick', text],
    queryFn: () => c.search.overview(text, ['conversations', 'contacts']),
    enabled: text.length >= 2,
    ...fresh,
  });
}
