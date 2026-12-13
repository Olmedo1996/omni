// Public API of the teams module: app/ and other modules import only from here.
export type { Team, TeamMember } from './domain/team';
export { ownTeams } from './domain/team';
export { useEnsureTeamMembers, useTeamMembers, useTeams } from './presentation/hooks/queries';
export { TeamsNavSlot } from './presentation/pages/teams-nav-slot';
export { createTeamsRoutes } from './presentation/routes';
