// Two-step sign-in (spec 0036): what the screens need, without HTTP.

/** Whether the person has it on, how many backup codes are left and which companies require it. */
export interface MfaStatus {
  enabled: boolean;
  pending: boolean;
  backupCodesLeft: number;
  /** How many passkeys the person has (spec 0046): one gives the two steps a company requires. */
  passkeys: number;
  requiredBy: string[];
}

/** What an authenticator app needs: the QR code (SVG) and the secret to type by hand. */
export interface MfaSetup {
  otpauthUrl: string;
  secret: string;
  qrSvg: string;
}

/** What the person gives at the second step: a code of the app, a backup code or a passkey (spec 0046). */
export type MfaFactor =
  | { code: string }
  | { backupCode: string }
  | { passkey: { token: string; credential: Record<string, unknown> } };

/** A browser that skips the second step until expiresAt (spec 0046). */
export interface TrustedDevice {
  id: string;
  /** Browser and system, such as "Chrome · macOS". */
  label: string;
  createdAt: Date;
  lastUsedAt: Date | null;
  expiresAt: Date;
  /** The browser in use now. */
  current: boolean;
}

/** The code of the app or the backup code is wrong or was already used. */
export class InvalidMfaCodeError extends Error {
  constructor() {
    super('invalid two-step code');
    this.name = 'InvalidMfaCodeError';
  }
}

/** The second step expired, was used, ran out of tries or the password changed: sign in again. */
export class MfaChallengeExpiredError extends Error {
  constructor() {
    super('two-step challenge expired');
    this.name = 'MfaChallengeExpiredError';
  }
}

/** A company of the person requires two-step sign-in, so it cannot be turned off. */
export class MfaRequiredByTenantError extends Error {
  constructor() {
    super('two-step sign-in required by a company');
    this.name = 'MfaRequiredByTenantError';
  }
}

/** Two-step sign-in changed meanwhile (already on, off, or nothing to confirm): reload the status. */
export class MfaStateChangedError extends Error {
  constructor() {
    super('two-step state changed');
    this.name = 'MfaStateChangedError';
  }
}

/** Three or fewer backup codes left: time to make new ones (spec 0036 §9). */
export const LOW_BACKUP_CODES = 3;
export const isLowOnBackupCodes = (s: MfaStatus) => s.enabled && s.backupCodesLeft <= LOW_BACKUP_CODES;

/** The QR code as an image source: the SVG is shown as an image, never as HTML. */
export const qrImageSource = (svg: string) => `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;

/** The 6 digits of an app code, from whatever the person typed or pasted ("123 456"). */
export const digitsOnly = (typed: string) => typed.replace(/\D/g, '').slice(0, 6);

/** A complete app code: exactly 6 digits. */
export const isCompleteCode = (typed: string) => digitsOnly(typed).length === 6;

/** The backup codes as a text file to save: one per line, with a title the caller translates. */
export const backupCodesFile = (title: string, codes: string[]) => `${title}\n\n${codes.join('\n')}\n`;
