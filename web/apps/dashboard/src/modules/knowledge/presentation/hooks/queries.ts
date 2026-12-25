import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { SourceFilter } from '../../domain/knowledge';

/** Every query of the module starts with this key; knowledge.changed makes them stale. */
export const KNOWLEDGE_KEY = ['knowledge'] as const;

/** The sources of the company. While a page is being read, it asks again every few seconds. */
export function useSources(filter: SourceFilter) {
  const c = useContainer();
  return useQuery({
    queryKey: [...KNOWLEDGE_KEY, 'sources', filter],
    queryFn: () => c.knowledge.list(filter),
    staleTime: 30_000,
    refetchInterval: (q) => (q.state.data?.items.some((s) => s.status === 'fetching') ? 3000 : false),
  });
}

/** One source with its whole text. */
export function useSource(id: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...KNOWLEDGE_KEY, 'source', id],
    queryFn: () => c.knowledge.get(id as string),
    enabled: id !== null,
  });
}

/** A search of the base, run when the person asks for it. */
export function useKnowledgeSearch(query: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...KNOWLEDGE_KEY, 'search', query],
    queryFn: () => c.knowledge.search(query),
    enabled: query.trim() !== '',
    retry: false,
    staleTime: 30_000,
  });
}

/** The help center settings (spec 0049). */
export function useHelpCenter() {
  const c = useContainer();
  return useQuery({ queryKey: [...KNOWLEDGE_KEY, 'help-center'], queryFn: () => c.knowledge.helpCenter() });
}

/** The categories of the help center, in their order. */
export function useCategories() {
  const c = useContainer();
  return useQuery({
    queryKey: [...KNOWLEDGE_KEY, 'categories'],
    queryFn: () => c.knowledge.categories(),
    staleTime: 30_000,
  });
}

/** The views and votes of a source over the last 30 days. */
export function useSourceStats(id: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...KNOWLEDGE_KEY, 'stats', id],
    queryFn: () => c.knowledge.stats(id as string),
    enabled: id !== null,
  });
}
