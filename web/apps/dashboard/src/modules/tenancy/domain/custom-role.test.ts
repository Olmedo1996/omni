import { describe, expect, it } from 'vitest';

import { choiceValue, hasPermission, parseChoice } from './custom-role';

describe('custom roles (spec 0056)', () => {
  it('turns a role choice into a select value and back', () => {
    expect(choiceValue({ kind: 'fixed', role: 'supervisor' })).toBe('supervisor');
    expect(choiceValue({ kind: 'custom', id: 'r1' })).toBe('custom:r1');
    expect(parseChoice('custom:r1')).toEqual({ kind: 'custom', id: 'r1' });
    expect(parseChoice('agent')).toEqual({ kind: 'fixed', role: 'agent' });
    expect(parseChoice('custom:')).toBeNull();
    expect(parseChoice('owner')).toBeNull();
  });

  it('goes by the permissions the API sent, else by the fixed role', () => {
    expect(hasPermission({ role: 'agent', permissions: ['reports.read'] }, 'reports.read')).toBe(true);
    expect(hasPermission({ role: 'agent', permissions: ['reports.read'] }, 'sla.apply')).toBe(false);
    // Older servers send no permissions: the fixed roles decide.
    expect(hasPermission({ role: 'supervisor' }, 'reports.read')).toBe(true);
    expect(hasPermission({ role: 'supervisor' }, 'contacts.delete')).toBe(false);
    expect(hasPermission({ role: 'admin' }, 'contacts.delete')).toBe(true);
    expect(hasPermission({ role: 'agent' }, 'reports.read')).toBe(false);
    expect(hasPermission(null, 'reports.read')).toBe(false);
  });
});
