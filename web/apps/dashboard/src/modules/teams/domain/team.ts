// What the teams screens work with (spec 0019). Plain data: no framework, no HTTP.

export type TeamRole = 'admin' | 'supervisor' | 'agent';

/** Limits the backend enforces; the forms check them first to save the round trip. */
export const MAX_TEAM_NAME = 60;
export const MAX_TEAM_DESCRIPTION = 200;

export interface Team {
  id: string;
  name: string;
  description: string;
  memberCount: number;
  /** Whether the person who asks belongs to the team. */
  isMember: boolean;
  /** Whether its conversations are handed out by themselves among its members (spec 0027). */
  autoAssign: boolean;
  createdAt: Date;
}

export interface TeamFields {
  name: string;
  description: string;
  /** Only when editing: new teams hand out automatically. */
  autoAssign?: boolean;
}

/** A partial change: a field left out stays as it is. */
export type TeamChanges = Partial<TeamFields>;

export interface TeamMember {
  userId: string;
  displayName: string;
  email: string;
  role: TeamRole;
  joinedAt: Date;
}

/** The teams of the person who asks, by name: what the inbox sidebar lists. */
export function ownTeams(teams: readonly Team[]): Team[] {
  return teams.filter((t) => t.isMember).sort((a, b) => a.name.localeCompare(b.name));
}
