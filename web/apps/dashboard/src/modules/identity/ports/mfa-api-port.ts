import type { MfaFactor, MfaSetup, MfaStatus, TrustedDevice } from '../domain/mfa';
import type { User } from '../domain/user';

/** The session opened by the second step; backupCodes when it set the app up (shown once). */
export interface MfaLoginResult {
  user: User;
  backupCodes?: string[];
}

/**
 * Two-step sign-in (spec 0036). Loaded lazily with the pages that use it, so the initial bundle
 * does not grow (ADR-0023). Failures reject with the errors of domain/mfa.ts and domain/errors.ts.
 */
export interface MfaApiPort {
  status(): Promise<MfaStatus>;
  /** Checks the password and returns a new pending setup. */
  start(password: string): Promise<MfaSetup>;
  /** Confirms the setup with a code of the app; returns the backup codes. */
  verify(code: string): Promise<string[]>;
  disable(password: string, factor: MfaFactor): Promise<void>;
  regenerateBackupCodes(code: string): Promise<string[]>;
  /** The second step of a login; remember keeps this browser for 30 days (spec 0046). */
  loginStep(challenge: string, factor: MfaFactor, remember?: boolean): Promise<MfaLoginResult>;
  /** The remembered devices of the person, latest use first (spec 0046). */
  devices(): Promise<TrustedDevice[]>;
  forgetDevice(id: string): Promise<void>;
  forgetDevices(): Promise<void>;
  /** The QR code of a login a company requires the app for (mode enroll). */
  enrollStart(challenge: string): Promise<MfaSetup>;
}
