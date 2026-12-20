import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRouter } from '@tanstack/react-router';

import { useContainer } from '@/shared/di/container-context';

import type { NewAccount, SetupInput } from '../../domain/member';
import type { Role } from '../../domain/role';
import type { NewTenant, SettingsChanges } from '../../domain/tenant';
import { INVITATIONS_KEY, MEMBERS_KEY, SETTINGS_KEY } from './queries';

/**
 * After the active company changes (switch, create, accept, leave) nothing cached may belong to
 * the previous one: clear everything and run the guards again.
 */
function useCompanyChanged() {
  const queryClient = useQueryClient();
  const router = useRouter();
  return async (to = '/') => {
    queryClient.clear();
    await router.navigate({ to });
    await router.invalidate();
  };
}

export function useSwitchTenant() {
  const c = useContainer();
  const changed = useCompanyChanged();
  return useMutation({ mutationFn: (id: string) => c.tenancy.switchTenant(id), onSuccess: () => changed() });
}

export function useCreateTenant() {
  const c = useContainer();
  const changed = useCompanyChanged();
  return useMutation({ mutationFn: (input: NewTenant) => c.tenancy.createTenant(input), onSuccess: () => changed() });
}

export function useUpdateTenant() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ changes, version }: { changes: SettingsChanges; version: number }) =>
      c.tenancy.updateTenant(changes, version),
    onSuccess: (saved) => {
      queryClient.setQueryData(SETTINGS_KEY, saved);
      // The switcher shows the name.
      void queryClient.invalidateQueries({ queryKey: ['tenancy', 'mine'] });
      void queryClient.invalidateQueries({ queryKey: ['tenancy', 'active'] });
    },
  });
}

export function useChangeRole() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ userId, role }: { userId: string; role: Role }) => c.tenancy.changeRole(userId, role),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: MEMBERS_KEY });
      // My own role may have changed (what the pages show depends on it).
      void queryClient.invalidateQueries({ queryKey: ['tenancy', 'active'] });
      void queryClient.invalidateQueries({ queryKey: ['tenancy', 'mine'] });
    },
  });
}

export function useRemoveMember() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (userId: string) => c.tenancy.removeMember(userId),
    onSettled: () => queryClient.invalidateQueries({ queryKey: MEMBERS_KEY }),
  });
}

export function useResetMemberMfa() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (userId: string) => c.tenancy.resetMemberMfa(userId),
    onSettled: () => queryClient.invalidateQueries({ queryKey: MEMBERS_KEY }),
  });
}

export function useLeaveTenant() {
  const c = useContainer();
  const changed = useCompanyChanged();
  return useMutation({ mutationFn: () => c.tenancy.leaveTenant(), onSuccess: () => changed() });
}

export function useInvite() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ email, role }: { email: string; role: Role }) => c.tenancy.invite(email, role),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: INVITATIONS_KEY }),
  });
}

export function useResendInvitation() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.tenancy.resendInvitation(id),
    onSettled: () => queryClient.invalidateQueries({ queryKey: INVITATIONS_KEY }),
  });
}

export function useRevokeInvitation() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.tenancy.revokeInvitation(id),
    onSettled: () => queryClient.invalidateQueries({ queryKey: INVITATIONS_KEY }),
  });
}

export function useAcceptInvitation() {
  const c = useContainer();
  const changed = useCompanyChanged();
  return useMutation({ mutationFn: () => c.tenancy.acceptInvitation(), onSuccess: () => changed() });
}

export function useAcceptInvitationNew() {
  const c = useContainer();
  return useMutation({ mutationFn: (account: NewAccount) => c.tenancy.acceptInvitationNew(account) });
}

export function useLogoutForInvitation() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => c.tenancy.logoutForInvitation(),
    onSuccess: () => queryClient.clear(),
  });
}

export function useRunSetup() {
  const c = useContainer();
  return useMutation({ mutationFn: (input: SetupInput) => c.tenancy.runSetup(input) });
}
