// Custom roles (spec 0056): the agent's permissions plus some more, and which conversations their
// members see. The backend decides; the panel only shows what the person may do.
import type { Role } from './role';

export type ConversationScope = 'all' | 'unassigned_and_own' | 'participating';

export const SCOPES: readonly ConversationScope[] = ['all', 'unassigned_and_own', 'participating'];

/** What a custom role may add to the agent's permissions, in the order the screen shows them. */
export type GrantablePermission =
  | 'conversations.reassign'
  | 'sla.apply'
  | 'contacts.block'
  | 'contacts.delete'
  | 'contacts.merge'
  | 'replies.manage'
  | 'reports.read'
  | 'knowledge.manage'
  | 'campaigns.read'
  | 'campaigns.manage'
  | 'deals.manage'
  | 'messages.redact'
  | 'orders.manage';

export const GRANTABLE: readonly GrantablePermission[] = [
  'conversations.reassign',
  'sla.apply',
  'contacts.block',
  'contacts.delete',
  'contacts.merge',
  'replies.manage',
  'reports.read',
  'knowledge.manage',
  'campaigns.read',
  'campaigns.manage',
  'deals.manage',
  'messages.redact',
  'orders.manage',
];

export const isGrantable = (p: unknown): p is GrantablePermission => GRANTABLE.some((g) => g === p);
export const isScope = (s: unknown): s is ConversationScope => SCOPES.some((x) => x === s);

/** The custom role of a member, as lists show it. */
export interface CustomRoleRef {
  id: string;
  name: string;
  scope: ConversationScope;
}

export interface CustomRole extends CustomRoleRef {
  description: string;
  permissions: GrantablePermission[];
  /** How many members have it. */
  members: number;
  version: number;
}

export interface CustomRoleInput {
  name: string;
  description: string;
  scope: ConversationScope;
  permissions: GrantablePermission[];
}

/** Where the members of a deleted role go: a fixed role, or another custom role. */
export type RoleChoice = { kind: 'fixed'; role: Role } | { kind: 'custom'; id: string };

/** A member's role as one value of a select: "admin" or "custom:<id>". */
export function choiceValue(c: RoleChoice): string {
  return c.kind === 'fixed' ? c.role : `custom:${c.id}`;
}

export function parseChoice(value: string): RoleChoice | null {
  if (value.startsWith('custom:')) return value.length > 7 ? { kind: 'custom', id: value.slice(7) } : null;
  return value === 'admin' || value === 'supervisor' || value === 'agent' ? { kind: 'fixed', role: value } : null;
}

/** What the built-in roles have of what a custom role can add, to show them side by side. */
export const BUILTIN_EXTRAS: Record<Role, readonly GrantablePermission[]> = {
  admin: GRANTABLE,
  supervisor: [
    'conversations.reassign',
    'sla.apply',
    'contacts.block',
    'contacts.merge',
    'replies.manage',
    'reports.read',
    'knowledge.manage',
    'campaigns.read',
    'messages.redact',
    'orders.manage',
  ],
  agent: [],
};

/** Whether the active company lets the person do p: its permissions when the API sent them, else the fixed role's. */
export function hasPermission(
  t: { role: Role; permissions?: readonly string[] } | null | undefined,
  p: string,
): boolean {
  if (!t) return false;
  if (t.permissions) return t.permissions.includes(p);
  return t.role === 'admin' || (t.role === 'supervisor' && BUILTIN_EXTRAS.supervisor.some((x) => x === p));
}
