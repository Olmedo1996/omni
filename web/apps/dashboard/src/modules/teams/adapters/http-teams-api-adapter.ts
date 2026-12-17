import {
  addTeamMembers,
  createTeam,
  deleteTeam,
  getTeam,
  listTeamMembers,
  listTeams,
  removeTeamMember,
  updateTeam,
} from '@omni/api-client';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type FieldError,
  ForbiddenError,
  InvalidMemberError,
  NotFoundError,
  RateLimitedError,
  TeamLimitReachedError,
  TeamNameTakenError,
  ValidationError,
} from '../domain/errors';
import type { Team, TeamChanges, TeamFields, TeamMember, TeamRole } from '../domain/team';
import type { TeamsApiPort } from '../ports/teams-api-port';

/** What every generated function resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number';

/** Thrown when a 2xx body does not have the shape of the contract. */
const bad = (res: Res) => new ApiError(res.status);

const CODES: Record<string, () => Error> = {
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
  team_name_taken: () => new TeamNameTakenError(),
  team_limit_reached: () => new TeamLimitReachedError(),
  invalid_member: () => new InvalidMemberError(),
};

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && str(res.data.code) ? res.data.code : undefined;
  if (code === 'validation_failed') {
    const errs = isRec(res.data) && Array.isArray(res.data.errors) ? (res.data.errors as unknown[]) : [];
    const fields: FieldError[] = errs.flatMap((e) =>
      isRec(e) && str(e.field) && str(e.code) ? [{ field: e.field, code: e.code }] : [],
    );
    return new ValidationError(fields);
  }
  if (code === 'rate_limited') {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

function ensureStatus(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

function items(res: Res): unknown[] {
  if (!isRec(res.data) || !Array.isArray(res.data.items)) throw bad(res);
  return res.data.items as unknown[];
}

function toTeam(res: Res, t: unknown = res.data): Team {
  if (
    !isRec(t) ||
    !str(t.id) ||
    !str(t.name) ||
    !num(t.member_count) ||
    typeof t.is_member !== 'boolean' ||
    !str(t.created_at)
  ) {
    throw bad(res);
  }
  return {
    id: t.id,
    name: t.name,
    description: str(t.description) ? t.description : '',
    memberCount: t.member_count,
    isMember: t.is_member,
    autoAssign: t.auto_assign !== false,
    createdAt: new Date(t.created_at),
  };
}

const ROLES: TeamRole[] = ['admin', 'supervisor', 'agent'];

function toMember(res: Res, m: unknown): TeamMember {
  if (
    !isRec(m) ||
    !str(m.user_id) ||
    !str(m.display_name) ||
    !str(m.email) ||
    !str(m.role) ||
    !ROLES.includes(m.role as TeamRole) ||
    !str(m.joined_at)
  ) {
    throw bad(res);
  }
  return {
    userId: m.user_id,
    displayName: m.display_name,
    email: m.email,
    role: m.role as TeamRole,
    joinedAt: new Date(m.joined_at),
  };
}

export class HttpTeamsApiAdapter implements TeamsApiPort {
  async listTeams(): Promise<Team[]> {
    const res = await listTeams();
    ensureStatus(res, 200);
    return items(res).map((t) => toTeam(res, t));
  }

  async getTeam(id: string): Promise<Team> {
    const res = await getTeam(id);
    ensureStatus(res, 200);
    return toTeam(res);
  }

  async createTeam(fields: TeamFields): Promise<Team> {
    const res = await createTeam({ name: fields.name, description: fields.description });
    ensureStatus(res, 201);
    return toTeam(res);
  }

  async updateTeam(id: string, changes: TeamChanges): Promise<Team> {
    const res = await updateTeam(id, {
      ...(changes.name === undefined ? {} : { name: changes.name }),
      ...(changes.description === undefined ? {} : { description: changes.description }),
      ...(changes.autoAssign === undefined ? {} : { auto_assign: changes.autoAssign }),
    });
    ensureStatus(res, 200);
    return toTeam(res);
  }

  async deleteTeam(id: string): Promise<void> {
    const res = await deleteTeam(id);
    ensureStatus(res, 204);
  }

  async listMembers(id: string): Promise<TeamMember[]> {
    const res = await listTeamMembers(id);
    ensureStatus(res, 200);
    return items(res).map((m) => toMember(res, m));
  }

  async addMembers(id: string, userIds: string[]): Promise<TeamMember[]> {
    const res = await addTeamMembers(id, { user_ids: userIds });
    ensureStatus(res, 200);
    return items(res).map((m) => toMember(res, m));
  }

  async removeMember(id: string, userId: string): Promise<void> {
    const res = await removeTeamMember(id, userId);
    ensureStatus(res, 204);
  }
}
