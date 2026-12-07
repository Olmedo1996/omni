import { queryOptions, useQuery } from '@tanstack/react-query';

import type { Container } from '@/shared/di/container';
import { useContainer } from '@/shared/di/container-context';

export const TENANCY_KEY = ['tenancy'] as const;

/** The company of the session, chosen if needed (null: no companies). Shared by the guard. */
export function activeTenantQueryOptions(container: Container) {
  return queryOptions({
    queryKey: [...TENANCY_KEY, 'active'],
    queryFn: () => container.tenancy.ensureActiveTenant(),
  });
}

export function useActiveTenant() {
  return useQuery(activeTenantQueryOptions(useContainer()));
}

export function useMyTenants() {
  const c = useContainer();
  return useQuery({ queryKey: [...TENANCY_KEY, 'mine'], queryFn: () => c.tenancy.listMyTenants() });
}

export const SETTINGS_KEY = [...TENANCY_KEY, 'settings'] as const;
export const MEMBERS_KEY = [...TENANCY_KEY, 'members'] as const;
export const INVITATIONS_KEY = [...TENANCY_KEY, 'invitations'] as const;

export function useTenantSettings() {
  const c = useContainer();
  return useQuery({ queryKey: SETTINGS_KEY, queryFn: () => c.tenancy.getTenant() });
}

export function useMembers() {
  const c = useContainer();
  return useQuery({ queryKey: MEMBERS_KEY, queryFn: () => c.tenancy.listMembers() });
}

export function useInvitations(enabled: boolean) {
  const c = useContainer();
  return useQuery({ queryKey: INVITATIONS_KEY, queryFn: () => c.tenancy.listInvitations(), enabled });
}

/** The invitation page: preview and whether there is a session. Never retried or cached. */
export function useInvitation(token: string | undefined) {
  const c = useContainer();
  return useQuery({
    queryKey: [...TENANCY_KEY, 'invitation'],
    queryFn: () => c.tenancy.openInvitation(token),
    retry: false,
    gcTime: 0,
    staleTime: Infinity,
  });
}

export function useSetupStatus() {
  const c = useContainer();
  return useQuery({ queryKey: [...TENANCY_KEY, 'setup'], queryFn: () => c.tenancy.getSetupStatus(), retry: false });
}
