import { describe, expect, it } from 'vitest';

import { presetForAddress, presetOf, presetValues } from './email';

describe('mail presets', () => {
  it('fills the servers of a provider and recognises them again', () => {
    const v = presetValues('gmail');
    expect(v).toMatchObject({ imap_host: 'imap.gmail.com', imap_port: '993', smtp_security: 'tls' });
    expect(presetOf(v)).toBe('gmail');
    expect(presetOf({ imap_host: 'mail.empresa.test', smtp_host: 'mail.empresa.test' })).toBe('other');
    expect(presetValues('other')).toEqual({});
  });

  it('guesses the provider from the address domain', () => {
    expect(presetForAddress('ana@gmail.com')).toBe('gmail');
    expect(presetForAddress('ana@Hotmail.com')).toBe('outlook');
    expect(presetForAddress('ana@yahoo.com.ar')).toBe('yahoo');
    expect(presetForAddress('ana@empresa.test')).toBeUndefined();
  });
});
