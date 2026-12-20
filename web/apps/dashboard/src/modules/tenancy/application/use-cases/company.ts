import type { Invitation, Member } from '../../domain/member';
import type { Role } from '../../domain/role';
import type { SettingsChanges, TenantSettings } from '../../domain/tenant';
import type { TenancyApiPort } from '../../ports/tenancy-api-port';

export type GetTenant = () => Promise<TenantSettings>;
export type UpdateTenant = (changes: SettingsChanges, version: number) => Promise<TenantSettings>;
export type ListMembers = () => Promise<Member[]>;
export type ChangeRole = (userId: string, role: Role) => Promise<Member>;
export type RemoveMember = (userId: string) => Promise<void>;
export type ResetMemberMfa = (userId: string) => Promise<void>;
export type LeaveTenant = () => Promise<void>;
export type ListInvitations = () => Promise<Invitation[]>;
export type Invite = (email: string, role: Role) => Promise<Invitation>;
export type ResendInvitation = (id: string) => Promise<void>;
export type RevokeInvitation = (id: string) => Promise<void>;

export function createGetTenant(api: TenancyApiPort): GetTenant {
  return () => api.getTenant();
}

/** Saves the settings if nobody changed them since `version` (else VersionConflictError). */
export function createUpdateTenant(api: TenancyApiPort): UpdateTenant {
  return (changes, version) =>
    api.updateTenant({ ...changes, name: changes.name === undefined ? undefined : changes.name.trim() }, version);
}

/** Members by name. */
export function createListMembers(api: TenancyApiPort): ListMembers {
  return async () => (await api.listMembers()).sort((a, b) => a.displayName.localeCompare(b.displayName));
}

export function createChangeRole(api: TenancyApiPort): ChangeRole {
  return (userId, role) => api.updateMember(userId, role);
}

export function createRemoveMember(api: TenancyApiPort): RemoveMember {
  return (userId) => api.removeMember(userId);
}

/** Turns off a member's two-step sign-in and closes their sessions (spec 0036 §5.6). */
export function createResetMemberMfa(api: TenancyApiPort): ResetMemberMfa {
  return (userId) => api.resetMemberMfa(userId);
}

export function createLeaveTenant(api: TenancyApiPort): LeaveTenant {
  return () => api.leaveTenant();
}

/** Open invitations, the newest expiry first. */
export function createListInvitations(api: TenancyApiPort): ListInvitations {
  return async () => (await api.listInvitations()).sort((a, b) => b.expiresAt.getTime() - a.expiresAt.getTime());
}

export function createInvite(api: TenancyApiPort): Invite {
  return (email, role) => api.createInvitation(email.trim(), role);
}

export function createResendInvitation(api: TenancyApiPort): ResendInvitation {
  return (id) => api.resendInvitation(id);
}

export function createRevokeInvitation(api: TenancyApiPort): RevokeInvitation {
  return (id) => api.revokeInvitation(id);
}
