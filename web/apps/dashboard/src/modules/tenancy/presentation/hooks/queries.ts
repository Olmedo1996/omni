import { queryOptions, useQuery } from '@tanstack/react-query';

import type { Container } from '@/shared/di/container';
import { useContainer } from '@/shared/di/container-context';
import { hasPermission } from '../../domain/custom-role';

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

/**
 * Whether the person may do p in the active company (spec 0056): their permissions, custom role
 * included. Only to show or hide actions: the backend decides.
 */
export function useCan(p: string): boolean {
  return hasPermission(useActiveTenant().data, p);
}

export const ROLES_KEY = [...TENANCY_KEY, 'roles'] as const;

/** The company's custom roles (spec 0056); enabled for the pages that show them. */
export function useCustomRoles(enabled = true) {
  const c = useContainer();
  return useQuery({ queryKey: ROLES_KEY, queryFn: () => c.roles.list(), enabled });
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

export const APPEARANCE_KEY = [...TENANCY_KEY, 'appearance'] as const;

/** The active company's look (spec 0057): everyone's panel wears it. */
export function useAppearance(enabled = true) {
  const c = useContainer();
  return useQuery({ queryKey: APPEARANCE_KEY, queryFn: () => c.appearance.get(), enabled, staleTime: 5 * 60_000 });
}
