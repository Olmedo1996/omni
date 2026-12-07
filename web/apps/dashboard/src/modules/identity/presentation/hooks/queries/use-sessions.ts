import { queryOptions, useQuery } from '@tanstack/react-query';

import type { Container } from '@/shared/di/container';
import { useContainer } from '@/shared/di/container-context';

export const SESSIONS_QUERY_KEY = ['identity', 'sessions'] as const;

export function sessionsQueryOptions(container: Container) {
  return queryOptions({ queryKey: SESSIONS_QUERY_KEY, queryFn: () => container.identity.listSessions() });
}

export function useSessions() {
  return useQuery(sessionsQueryOptions(useContainer()));
}
