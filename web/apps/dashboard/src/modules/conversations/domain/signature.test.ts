import { describe, expect, it } from 'vitest';

import { signatureLength, signsByDefault, withSignature } from './signature';

describe('signature (spec 0080)', () => {
  it('starts on where the person chose, and never without a signature', () => {
    const sig = { body: 'Ana', defaultOn: 'email' as const };
    expect(signsByDefault(sig, true)).toBe(true);
    expect(signsByDefault(sig, false)).toBe(false);
    expect(signsByDefault({ ...sig, defaultOn: 'all' }, false)).toBe(true);
    expect(signsByDefault({ ...sig, defaultOn: 'none' }, true)).toBe(false);
    expect(signsByDefault({ body: '', defaultOn: 'all' }, true)).toBe(false);
    expect(signsByDefault(undefined, true)).toBe(false);
  });

  it('adds the signature after a blank line, and nothing to an empty reply', () => {
    expect(withSignature('Hola, ya está.  ', ' Ana\nSoporte ')).toBe('Hola, ya está.\n\nAna\nSoporte');
    expect(withSignature('', 'Ana')).toBe('');
    expect(withSignature('Hola', '  ')).toBe('Hola');
    expect(signatureLength(' Ana ')).toBe(5);
    expect(signatureLength('')).toBe(0);
    expect(withSignature('Hola', 'Ana\nSoporte', true)).toBe('Hola\n\nAna  \nSoporte');
    expect(signatureLength('Ana\nSoporte', true)).toBe(15);
  });
});
