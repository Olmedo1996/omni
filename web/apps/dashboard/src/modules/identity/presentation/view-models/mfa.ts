// Two-step sign-in (spec 0036): messages for its errors and what the screens show.

import { type Message, msg } from '@/shared/i18n/message';

import { MfaRequiredError } from '../../domain/errors';
import {
  InvalidMfaCodeError,
  isLowOnBackupCodes,
  MfaChallengeExpiredError,
  MfaRequiredByTenantError,
  MfaStateChangedError,
  type MfaStatus,
} from '../../domain/mfa';
import {
  LastFactorError,
  PasskeyCancelledError,
  PasskeyInvalidError,
  PasskeysUnsupportedError,
  UserVerificationRequiredError,
} from '../../domain/passkey';
import { formErrorMessage } from './auth-error';

/** Message for an error of a two-step call; the rest as the identity forms say them. */
export function mfaErrorMessage(err: unknown): Message | undefined {
  if (!err || err instanceof MfaRequiredError) return undefined;
  if (err instanceof InvalidMfaCodeError) return { key: msg('mfa.errors.invalidCode') };
  if (err instanceof MfaChallengeExpiredError) return { key: msg('mfa.errors.expired') };
  if (err instanceof MfaRequiredByTenantError) return { key: msg('mfa.errors.requiredByTenant') };
  if (err instanceof MfaStateChangedError) return { key: msg('mfa.errors.changed') };
  if (err instanceof PasskeyCancelledError) return undefined;
  if (err instanceof PasskeyInvalidError) return { key: msg('mfa.passkeys.errors.invalid') };
  if (err instanceof UserVerificationRequiredError) return { key: msg('mfa.passkeys.errors.userVerification') };
  if (err instanceof LastFactorError) return { key: msg('mfa.passkeys.errors.lastFactor') };
  if (err instanceof PasskeysUnsupportedError) return { key: msg('mfa.passkeys.errors.unsupported') };
  return formErrorMessage(err);
}

/** What the profile card shows about the person's two-step sign-in. */
export interface MfaCardView {
  enabled: boolean;
  /** A company requires it and the person has none: the card opens the setup at once. */
  required: boolean;
  /** Cannot be turned off: a company requires it. */
  locked: boolean;
  codesLeft?: Message;
  lowCodes: boolean;
}

export function toMfaCardView(s: MfaStatus): MfaCardView {
  return {
    enabled: s.enabled,
    // Spec 0046: a passkey also gives the two steps a company requires.
    required: !s.enabled && s.passkeys === 0 && s.requiredBy.length > 0,
    locked: s.enabled && s.passkeys === 0 && s.requiredBy.length > 0,
    codesLeft: s.enabled ? { key: msg('mfa.codesLeft'), values: { count: s.backupCodesLeft } } : undefined,
    lowCodes: isLowOnBackupCodes(s),
  };
}
