import type { AccountState, Invitation, InvitationPreview, Member, NewAccount, SetupInput } from '../domain/member';
import type { Role } from '../domain/role';
import type { ActiveTenant, MyTenants, NewTenant, SettingsChanges, TenantSettings } from '../domain/tenant';

export type { AccountState };

/**
 * What the tenancy use cases need from the backend, one method per endpoint (spec 0004 §7).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface TenancyApiPort {
  listMyTenants(): Promise<MyTenants>;
  setActiveTenant(tenantId: string): Promise<ActiveTenant>;
  createTenant(input: NewTenant): Promise<ActiveTenant>;
  getTenant(): Promise<TenantSettings>;
  updateTenant(changes: SettingsChanges, version: number): Promise<TenantSettings>;
  listMembers(): Promise<Member[]>;
  updateMember(userId: string, role: Role): Promise<Member>;
  removeMember(userId: string): Promise<void>;
  resetMemberMfa(userId: string): Promise<void>;
  leaveTenant(): Promise<void>;
  listInvitations(): Promise<Invitation[]>;
  createInvitation(email: string, role: Role): Promise<Invitation>;
  resendInvitation(id: string): Promise<void>;
  revokeInvitation(id: string): Promise<void>;
  previewInvitation(token: string): Promise<InvitationPreview>;
  acceptInvitation(token: string): Promise<ActiveTenant>;
  acceptInvitationNew(token: string, account: NewAccount): Promise<void>;
  getSetupStatus(): Promise<{ available: boolean }>;
  runSetup(input: SetupInput): Promise<void>;
}
