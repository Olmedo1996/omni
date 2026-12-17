import { describe, expect, it, vi } from 'vitest';

import type { Team, TeamMember } from '../../domain/team';
import { fakeTeamsApi } from './fake-teams-api';
import {
  createAddTeamMembers,
  createCreateTeam,
  createListTeamMembers,
  createListTeams,
  createUpdateTeam,
} from './teams';

const team = (name: string, isMember = false): Team => ({
  id: name,
  name,
  description: '',
  memberCount: 0,
  isMember,
  autoAssign: true,
  createdAt: new Date(0),
});

const member = (displayName: string): TeamMember => ({
  userId: displayName,
  displayName,
  email: `${displayName}@example.com`,
  role: 'agent',
  joinedAt: new Date(0),
});

describe('teams use cases', () => {
  it('lists the teams by name', async () => {
    const list = createListTeams(fakeTeamsApi({ listTeams: async () => [team('Ventas'), team('Billing')] }));
    expect((await list()).map((t) => t.name)).toEqual(['Billing', 'Ventas']);
  });

  it('trims the name and the description when creating', async () => {
    const createTeam = vi.fn(async () => team('Soporte'));
    await createCreateTeam(fakeTeamsApi({ createTeam }))({ name: '  Soporte ', description: ' Nivel 1 ' });
    expect(createTeam).toHaveBeenCalledWith({ name: 'Soporte', description: 'Nivel 1' });
  });

  it('sends only the fields that change, trimmed', async () => {
    const updateTeam = vi.fn(async () => team('Soporte'));
    await createUpdateTeam(fakeTeamsApi({ updateTeam }))('t1', { name: ' Soporte ' });
    expect(updateTeam).toHaveBeenCalledWith('t1', { name: 'Soporte' });
  });

  it('a change of nothing makes no update request', async () => {
    const updateTeam = vi.fn(async () => team('X'));
    const getTeam = vi.fn(async () => team('X'));
    await createUpdateTeam(fakeTeamsApi({ updateTeam, getTeam }))('t1', {});
    expect(updateTeam).not.toHaveBeenCalled();
    expect(getTeam).toHaveBeenCalledWith('t1');
  });

  it('adds each person once and returns the members by name', async () => {
    const addMembers = vi.fn(async () => [member('Zoe'), member('Ana')]);
    const result = await createAddTeamMembers(fakeTeamsApi({ addMembers }))('t1', ['u1', 'u1', 'u2']);
    expect(addMembers).toHaveBeenCalledWith('t1', ['u1', 'u2']);
    expect(result.map((m) => m.displayName)).toEqual(['Ana', 'Zoe']);
  });

  it('lists the members by name', async () => {
    const list = createListTeamMembers(fakeTeamsApi({ listMembers: async () => [member('Zoe'), member('Ana')] }));
    expect((await list('t1')).map((m) => m.displayName)).toEqual(['Ana', 'Zoe']);
  });
});
