import { describe, expect, it } from 'vitest';

import { can, type Permission, ROLES, type Role } from './role';

// The matrix of spec 0004 §3 and spec 0007 §3, same as the backend.
const EVERYONE: Permission[] = ['tenant.read', 'members.read', 'contacts.read', 'contacts.write'];
const ALL: Permission[] = [
  ...EVERYONE,
  'tenant.update',
  'members.manage',
  'invitations.manage',
  'contacts.block',
  'contacts.merge',
  'contacts.delete',
  'contacts.erase',
];
const GRANTED: Record<Role, Permission[]> = {
  admin: ALL,
  supervisor: [...EVERYONE, 'contacts.block', 'contacts.merge'],
  agent: EVERYONE,
};

describe('can', () => {
  for (const role of ROLES) {
    for (const permission of ALL) {
      const expected = GRANTED[role].includes(permission);
      it(`${role} ${expected ? 'can' : 'cannot'} ${permission}`, () => {
        expect(can(role, permission)).toBe(expected);
      });
    }
  }
});
