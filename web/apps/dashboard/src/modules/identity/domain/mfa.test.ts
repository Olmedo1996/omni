import { describe, expect, it } from 'vitest';

import { backupCodesFile, digitsOnly, isCompleteCode, isLowOnBackupCodes, type MfaStatus, qrImageSource } from './mfa';

const status = (over: Partial<MfaStatus> = {}): MfaStatus => ({
  enabled: true,
  pending: false,
  backupCodesLeft: 10,
  passkeys: 0,
  requiredBy: [],
  ...over,
});

describe('two-step sign-in helpers (spec 0036)', () => {
  it('keeps only six digits of what is typed or pasted', () => {
    expect(digitsOnly('123 456')).toBe('123456');
    expect(digitsOnly('12-34-56-78')).toBe('123456');
    expect(isCompleteCode('12345')).toBe(false);
    expect(isCompleteCode(' 123 456 ')).toBe(true);
  });

  it('warns about backup codes from three left, only when it is on', () => {
    expect(isLowOnBackupCodes(status({ backupCodesLeft: 4 }))).toBe(false);
    expect(isLowOnBackupCodes(status({ backupCodesLeft: 3 }))).toBe(true);
    expect(isLowOnBackupCodes(status({ enabled: false, backupCodesLeft: 0 }))).toBe(false);
  });

  it('shows the QR as an image, never as markup in the page', () => {
    const src = qrImageSource('<svg><rect/></svg>');
    expect(src.startsWith('data:image/svg+xml;charset=utf-8,')).toBe(true);
    expect(src).not.toContain('<');
  });

  it('writes the codes one per line under a title', () => {
    expect(backupCodesFile('Codes', ['AAAAA-BBBBB', 'CCCCC-DDDDD'])).toBe('Codes\n\nAAAAA-BBBBB\nCCCCC-DDDDD\n');
  });
});
