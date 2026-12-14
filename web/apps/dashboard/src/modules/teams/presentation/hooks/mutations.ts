import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { TeamChanges, TeamFields } from '../../domain/team';
import { TEAMS_KEY } from './queries';

export function useCreateTeam() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (fields: TeamFields) => c.teams.createTeam(fields),
    onSettled: () => qc.invalidateQueries({ queryKey: TEAMS_KEY }),
  });
}

export function useUpdateTeam(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (changes: TeamChanges) => c.teams.updateTeam(id, changes),
    onSuccess: (saved) => qc.setQueryData([...TEAMS_KEY, 'detail', id], saved),
    onSettled: () => qc.invalidateQueries({ queryKey: [...TEAMS_KEY, 'list'] }),
  });
}

/** Deleting a team leaves its conversations without a team, so the inbox is refreshed too. */
export function useDeleteTeam(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => c.teams.deleteTeam(id),
    onSuccess: () => {
      qc.removeQueries({ queryKey: [...TEAMS_KEY, 'detail', id] });
      qc.removeQueries({ queryKey: [...TEAMS_KEY, 'members', id] });
      void qc.invalidateQueries({ queryKey: ['conversations'] });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: [...TEAMS_KEY, 'list'] }),
  });
}

export function useAddTeamMembers(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (userIds: string[]) => c.teams.addMembers(id, userIds),
    onSuccess: (members) => qc.setQueryData([...TEAMS_KEY, 'members', id], members),
    onSettled: () => qc.invalidateQueries({ queryKey: TEAMS_KEY }),
  });
}

export function useRemoveTeamMember(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (userId: string) => c.teams.removeMember(id, userId),
    onSettled: () => qc.invalidateQueries({ queryKey: TEAMS_KEY }),
  });
}
