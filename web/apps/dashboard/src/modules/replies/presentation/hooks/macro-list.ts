import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

// The query keys and the list of macros the command palette reads: kept apart from the other
// hooks so that only this loads with the router (ADR-0023).

export const REPLIES_KEY = ['replies'] as const;
export const MACROS_KEY = ['macros'] as const;

export function useMacros() {
  const c = useContainer();
  return useQuery({ queryKey: [...MACROS_KEY, 'list'], queryFn: () => c.replies.listMacros(), staleTime: 60_000 });
}
