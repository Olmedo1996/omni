import { describe, expect, it } from 'vitest';

import { can, displayName, type Permission } from './contact';

describe('can', () => {
  const matrix: [string | undefined, Permission[]][] = [
    ['admin', ['read', 'write', 'block', 'merge', 'delete', 'erase']],
    ['supervisor', ['read', 'write', 'block', 'merge']],
    ['agent', ['read', 'write']],
    ['stranger', []],
    [undefined, []],
  ];
  it.each(matrix)('%s may %j and nothing else', (role, allowed) => {
    for (const p of ['read', 'write', 'block', 'merge', 'delete', 'erase'] as const) {
      expect(can(role, p)).toBe(allowed.includes(p));
    }
  });
});

describe('displayName', () => {
  it('prefers the name, then the email, then the phone', () => {
    expect(displayName({ name: 'Ana', email: 'a@x.com', phone: '+34600000000' })).toBe('Ana');
    expect(displayName({ name: null, email: 'a@x.com', phone: '+34600000000' })).toBe('a@x.com');
    expect(displayName({ name: '', email: null, phone: '+34600000000' })).toBe('+34600000000');
    expect(displayName({ name: null, email: null, phone: null })).toBe('');
  });
});
