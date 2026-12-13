import type { TeamsApiPort } from '../../ports/teams-api-port';

const notFaked = (name: string) => () => Promise.reject(new Error(`${name} not faked`));

/** A port whose methods reject unless the test overrides them. Only for tests. */
export function fakeTeamsApi(overrides: Partial<TeamsApiPort> = {}): TeamsApiPort {
  const names: (keyof TeamsApiPort)[] = [
    'listTeams',
    'getTeam',
    'createTeam',
    'updateTeam',
    'deleteTeam',
    'listMembers',
    'addMembers',
    'removeMember',
  ];
  return Object.fromEntries(names.map((n) => [n, overrides[n] ?? notFaked(n)])) as unknown as TeamsApiPort;
}
