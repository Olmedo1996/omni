import { queryOptions, useQuery } from '@tanstack/react-query';

import type { Container } from '@/shared/di/container';
import { useContainer } from '@/shared/di/container-context';

export const CURRENT_USER_QUERY_KEY = ['identity', 'current-user'] as const;

/** queryOptions factory: the hook and route loaders/guards share it (ADR-0036). */
export function currentUserQueryOptions(container: Container) {
  return queryOptions({
    queryKey: CURRENT_USER_QUERY_KEY,
    queryFn: () => container.identity.getCurrentUser(),
  });
}

export function useCurrentUser() {
  return useQuery(currentUserQueryOptions(useContainer()));
}
