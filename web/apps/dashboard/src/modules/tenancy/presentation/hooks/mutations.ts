import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRouter } from '@tanstack/react-router';

import { useContainer } from '@/shared/di/container-context';

import type { ImageKind, Look } from '../../domain/appearance';
import type { CustomRoleInput, RoleChoice } from '../../domain/custom-role';
import type { NewAccount, SetupInput } from '../../domain/member';
import type { Role } from '../../domain/role';
import type { NewTenant, SettingsChanges } from '../../domain/tenant';
import { APPEARANCE_KEY, INVITATIONS_KEY, MEMBERS_KEY, ROLES_KEY, SETTINGS_KEY } from './queries';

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
    // A fixed role keeps its own call; a custom role goes through the roles port (spec 0056).
    mutationFn: ({ userId, choice }: { userId: string; choice: RoleChoice }) =>
      choice.kind === 'fixed' ? c.tenancy.changeRole(userId, choice.role) : c.roles.setMemberRole(userId, choice),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: MEMBERS_KEY });
      // My own role may have changed (what the pages show depends on it).
      void queryClient.invalidateQueries({ queryKey: ['tenancy', 'active'] });
      void queryClient.invalidateQueries({ queryKey: ['tenancy', 'mine'] });
      void queryClient.invalidateQueries({ queryKey: ROLES_KEY });
    },
  });
}

/** Spec 0056: what changes after a role is made, changed or deleted. */
function useRolesChanged() {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: ROLES_KEY });
    void queryClient.invalidateQueries({ queryKey: MEMBERS_KEY });
    void queryClient.invalidateQueries({ queryKey: ['tenancy', 'active'] });
  };
}

export function useCreateCustomRole() {
  const c = useContainer();
  const changed = useRolesChanged();
  return useMutation({ mutationFn: (input: CustomRoleInput) => c.roles.create(input), onSuccess: changed });
}

export function useUpdateCustomRole() {
  const c = useContainer();
  const changed = useRolesChanged();
  return useMutation({
    mutationFn: ({ id, input, version }: { id: string; input: CustomRoleInput; version: number }) =>
      c.roles.update(id, input, version),
    onSettled: changed,
  });
}

export function useDeleteCustomRole() {
  const c = useContainer();
  const changed = useRolesChanged();
  return useMutation({
    mutationFn: ({ id, version, moveTo }: { id: string; version: number; moveTo: RoleChoice }) =>
      c.roles.remove(id, version, moveTo),
    onSettled: changed,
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

/** Saves the company's look; the cache takes the answer, so the panel wears it at once. */
export function useUpdateAppearance() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ look, version }: { look: Look; version: number }) => c.appearance.update(look, version),
    onSuccess: (a) => qc.setQueryData(APPEARANCE_KEY, a),
    onError: () => qc.invalidateQueries({ queryKey: APPEARANCE_KEY }),
  });
}

/** Puts or removes one image of the company's look; its version stays, so the form keeps its edits. */
export function useSetAppearanceImage() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ kind, file }: { kind: ImageKind; file: File | null }) => c.appearance.setImage(kind, file),
    onSuccess: (a) => qc.setQueryData(APPEARANCE_KEY, a),
  });
}
