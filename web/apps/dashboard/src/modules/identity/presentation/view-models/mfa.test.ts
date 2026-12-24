import { describe, expect, it } from 'vitest';

import { InvalidMfaCodeError, MfaRequiredByTenantError } from '../../domain/mfa';
import { mfaErrorMessage, toMfaCardView } from './mfa';

describe('two-step card view (spec 0036)', () => {
  it('asks to set it up when a company requires it and locks turning it off once on', () => {
    expect(
      toMfaCardView({ enabled: false, pending: false, backupCodesLeft: 0, passkeys: 0, requiredBy: ['Acme'] }),
    ).toMatchObject({
      required: true,
      locked: false,
      codesLeft: undefined,
    });
    expect(
      toMfaCardView({ enabled: true, pending: false, backupCodesLeft: 2, passkeys: 0, requiredBy: ['Acme'] }),
    ).toMatchObject({
      required: false,
      locked: true,
      lowCodes: true,
      codesLeft: { values: { count: 2 } },
    });
  });

  it('takes a passkey as the two steps a company requires (spec 0046)', () => {
    expect(
      toMfaCardView({ enabled: false, pending: false, backupCodesLeft: 0, passkeys: 1, requiredBy: ['Acme'] }),
    ).toMatchObject({
      required: false,
    });
    expect(
      toMfaCardView({ enabled: true, pending: false, backupCodesLeft: 5, passkeys: 1, requiredBy: ['Acme'] }),
    ).toMatchObject({
      locked: false,
    });
  });

  it('explains the errors of the two-step calls', () => {
    expect(mfaErrorMessage(new InvalidMfaCodeError())).toEqual({ key: 'mfa.errors.invalidCode' });
    expect(mfaErrorMessage(new MfaRequiredByTenantError())).toEqual({ key: 'mfa.errors.requiredByTenant' });
    expect(mfaErrorMessage(undefined)).toBeUndefined();
  });
});
