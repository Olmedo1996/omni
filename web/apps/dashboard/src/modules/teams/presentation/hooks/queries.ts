import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

import { useContainer } from '@/shared/di/container-context';

export const TEAMS_KEY = ['teams'] as const;

/** Every team of the company. One query for the whole app: the inbox resolves names from it. */
export function useTeams() {
  const c = useContainer();
  return useQuery({ queryKey: [...TEAMS_KEY, 'list'], queryFn: () => c.teams.listTeams(), staleTime: 60_000 });
}

export function useTeam(id: string) {
  const c = useContainer();
  return useQuery({ queryKey: [...TEAMS_KEY, 'detail', id], queryFn: () => c.teams.getTeam(id), retry: false });
}

/** Members of a team; an empty id asks nothing. */
export function useTeamMembers(id: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...TEAMS_KEY, 'members', id],
    queryFn: () => c.teams.listMembers(id),
    enabled: id !== '',
  });
}

/** Members of a team from the cache, or asked once: for a check right before an action. */
export function useEnsureTeamMembers() {
  const c = useContainer();
  const qc = useQueryClient();
  return useCallback(
    (id: string) =>
      qc.ensureQueryData({ queryKey: [...TEAMS_KEY, 'members', id], queryFn: () => c.teams.listMembers(id) }),
    [c, qc],
  );
}
