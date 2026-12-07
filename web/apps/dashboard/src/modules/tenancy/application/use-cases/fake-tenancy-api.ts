import type { TenancyApiPort } from '../../ports/tenancy-api-port';

const notFaked = (name: string) => () => Promise.reject(new Error(`${name} not faked`));

/** A port whose methods reject unless the test overrides them. Only for tests. */
export function fakeTenancyApi(overrides: Partial<TenancyApiPort> = {}): TenancyApiPort {
  const names: (keyof TenancyApiPort)[] = [
    'listMyTenants',
    'setActiveTenant',
    'createTenant',
    'getTenant',
    'updateTenant',
    'listMembers',
    'updateMember',
    'removeMember',
    'leaveTenant',
    'listInvitations',
    'createInvitation',
    'resendInvitation',
    'revokeInvitation',
    'previewInvitation',
    'acceptInvitation',
    'acceptInvitationNew',
    'getSetupStatus',
    'runSetup',
  ];
  return Object.fromEntries(names.map((n) => [n, overrides[n] ?? notFaked(n)])) as unknown as TenancyApiPort;
}
