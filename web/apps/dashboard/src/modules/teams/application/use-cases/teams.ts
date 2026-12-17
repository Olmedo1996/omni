import type { Team, TeamChanges, TeamFields, TeamMember } from '../../domain/team';
import type { TeamsApiPort } from '../../ports/teams-api-port';

export type ListTeams = () => Promise<Team[]>;
export type GetTeam = (id: string) => Promise<Team>;
export type CreateTeam = (fields: TeamFields) => Promise<Team>;
export type UpdateTeam = (id: string, changes: TeamChanges) => Promise<Team>;
export type DeleteTeam = (id: string) => Promise<void>;
export type ListTeamMembers = (id: string) => Promise<TeamMember[]>;
export type AddTeamMembers = (id: string, userIds: string[]) => Promise<TeamMember[]>;
export type RemoveTeamMember = (id: string, userId: string) => Promise<void>;

const byName =
  <T>(name: (v: T) => string) =>
  (a: T, b: T) =>
    name(a).localeCompare(name(b));

/** The teams of the company, by name. */
export function createListTeams(api: TeamsApiPort): ListTeams {
  return async () => (await api.listTeams()).sort(byName((t) => t.name));
}

export function createGetTeam(api: TeamsApiPort): GetTeam {
  return (id) => api.getTeam(id);
}

/** The name and the description go trimmed, as the backend keeps them. */
export function createCreateTeam(api: TeamsApiPort): CreateTeam {
  return (fields) => api.createTeam({ name: fields.name.trim(), description: fields.description.trim() });
}

/** Sends only what changed; a change of nothing makes no request. */
export function createUpdateTeam(api: TeamsApiPort): UpdateTeam {
  return async (id, changes) => {
    const name = changes.name?.trim();
    const description = changes.description?.trim();
    const patch: TeamChanges = {
      ...(name === undefined ? {} : { name }),
      ...(description === undefined ? {} : { description }),
      ...(changes.autoAssign === undefined ? {} : { autoAssign: changes.autoAssign }),
    };
    if (Object.keys(patch).length === 0) return api.getTeam(id);
    return api.updateTeam(id, patch);
  };
}

export function createDeleteTeam(api: TeamsApiPort): DeleteTeam {
  return (id) => api.deleteTeam(id);
}

export function createListTeamMembers(api: TeamsApiPort): ListTeamMembers {
  return async (id) => (await api.listMembers(id)).sort(byName((m) => m.displayName));
}

/** Adds people once each; the result is the whole list, by name. */
export function createAddTeamMembers(api: TeamsApiPort): AddTeamMembers {
  return async (id, userIds) => (await api.addMembers(id, [...new Set(userIds)])).sort(byName((m) => m.displayName));
}

export function createRemoveTeamMember(api: TeamsApiPort): RemoveTeamMember {
  return (id, userId) => api.removeMember(id, userId);
}
