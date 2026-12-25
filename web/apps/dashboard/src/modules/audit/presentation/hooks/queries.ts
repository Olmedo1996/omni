import { useInfiniteQuery, useMutation, useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { AuditFilter } from '../../domain/audit';

export const AUDIT_KEY = ['audit'] as const;

/** The log, page by page, newest first. */
export function useAuditLog(filter: AuditFilter) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...AUDIT_KEY, 'list', filter],
    queryFn: ({ pageParam }) => c.audit.list(filter, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

export function useAuditActions() {
  const c = useContainer();
  return useQuery({ queryKey: [...AUDIT_KEY, 'actions'], queryFn: () => c.audit.actions(), staleTime: Infinity });
}

export function useAuditExport() {
  const c = useContainer();
  return useMutation({ mutationFn: (f: AuditFilter) => c.audit.exportCsv(f) });
}
