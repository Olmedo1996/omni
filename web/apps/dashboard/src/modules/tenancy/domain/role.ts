// Roles and permissions of a company (spec 0004 §3). The same matrix as the backend, only to
// show or hide actions: the backend decides.

export type Role = 'admin' | 'supervisor' | 'agent';

export const ROLES: readonly Role[] = ['admin', 'supervisor', 'agent'];

export type Permission =
  | 'tenant.read'
  | 'members.read'
  | 'tenant.update'
  | 'members.manage'
  | 'invitations.manage'
  | 'contacts.read'
  | 'contacts.write'
  | 'contacts.block'
  | 'contacts.merge'
  | 'contacts.delete'
  | 'contacts.erase';

// Spec 0004 §3, spec 0007 §3 and spec 0037 §3: every role reads, and writes contacts; the supervisor
// also blocks and merges them; the rest is admin only.
const SUPERVISOR_EXTRA: readonly Permission[] = ['contacts.block', 'contacts.merge'];
const ADMIN_ONLY: readonly Permission[] = [
  'tenant.update',
  'members.manage',
  'invitations.manage',
  'contacts.delete',
  'contacts.erase',
];

export function can(role: Role, permission: Permission): boolean {
  if (role === 'admin') return true;
  if (ADMIN_ONLY.includes(permission)) return false;
  if (SUPERVISOR_EXTRA.includes(permission)) return role === 'supervisor';
  return role === 'supervisor' || role === 'agent';
}

export function isRole(value: unknown): value is Role {
  return value === 'admin' || value === 'supervisor' || value === 'agent';
}
