import type { Team, TeamChanges, TeamFields, TeamMember } from '../domain/team';

/**
 * What the teams use cases need from the backend, one method per endpoint (spec 0019 §5).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface TeamsApiPort {
  listTeams(): Promise<Team[]>;
  getTeam(id: string): Promise<Team>;
  createTeam(fields: TeamFields): Promise<Team>;
  updateTeam(id: string, changes: TeamChanges): Promise<Team>;
  deleteTeam(id: string): Promise<void>;
  listMembers(id: string): Promise<TeamMember[]>;
  addMembers(id: string, userIds: string[]): Promise<TeamMember[]>;
  removeMember(id: string, userId: string): Promise<void>;
}
