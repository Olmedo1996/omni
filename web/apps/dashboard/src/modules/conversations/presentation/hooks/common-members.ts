import { useQueries } from '@tanstack/react-query';

import { INBOXES_KEY } from '@/modules/inboxes';
import { useContainer } from '@/shared/di/container-context';

// Here and not in inboxes/ so that only the inbox, a lazy page, loads it (ADR-0023). It shares the
// inboxes module's cache of member lists through INBOXES_KEY.

/**
 * The people who are members of every one of these inboxes (spec 0026 §4, bulk assign): null
 * while any list loads or when one could not be read.
 */
export function useCommonInboxMembers(ids: readonly string[]): { userId: string; displayName: string }[] | null {
  const c = useContainer();
  const lists = useQueries({
    queries: ids.map((id) => ({ queryKey: [...INBOXES_KEY, 'members', id], queryFn: () => c.inboxes.listMembers(id) })),
  });
  if (ids.length === 0 || lists.some((q) => !q.data)) return null;
  const [first, ...rest] = lists.map((q) => q.data ?? []);
  return (first ?? [])
    .filter((m) => rest.every((list) => list.some((o) => o.userId === m.userId)))
    .map((m) => ({ userId: m.userId, displayName: m.displayName }));
}
