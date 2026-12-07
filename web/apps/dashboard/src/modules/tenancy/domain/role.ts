// Roles and permissions of a company (spec 0004 §3). The same matrix as the backend, only to
// show or hide actions: the backend decides.

export type Role = 'admin' | 'supervisor' | 'agent';

export const ROLES: readonly Role[] = ['admin', 'supervisor', 'agent'];

export type Permission = 'tenant.read' | 'members.read' | 'tenant.update' | 'members.manage' | 'invitations.manage';

const ADMIN_ONLY: readonly Permission[] = ['tenant.update', 'members.manage', 'invitations.manage'];

export function can(role: Role, permission: Permission): boolean {
  return role === 'admin' || !ADMIN_ONLY.includes(permission);
}

export function isRole(value: unknown): value is Role {
  return value === 'admin' || value === 'supervisor' || value === 'agent';
}
