import type { Session } from '../domain/session';
import type { Locale, User } from '../domain/user';

export interface SignupInput {
  email: string;
  displayName: string;
  password: string;
  /** IANA time zone of the browser; the backend falls back to UTC. */
  timeZone?: string;
}

export interface ProfileChanges {
  displayName?: string;
  locale?: Locale;
  timeZone?: string;
}

/**
 * What the identity use cases need from the backend, one method per endpoint (spec 0003 §7).
 * Adapters implement it; tests fake it. Failures reject with the errors of domain/errors.ts;
 * protected methods reject with UnauthenticatedError when the session ended.
 */
export interface IdentityApiPort {
  /** The signed-in user, or `null` when there is no valid session (401). Throws on any other failure. */
  getCurrentUser(): Promise<User | null>;
  login(email: string, password: string): Promise<User>;
  /** Closes the current session. Succeeds also when there was none. */
  logout(): Promise<void>;
  signup(input: SignupInput): Promise<void>;
  verifyEmail(token: string): Promise<void>;
  resendVerification(email: string): Promise<void>;
  forgotPassword(email: string): Promise<void>;
  resetPassword(token: string, password: string): Promise<void>;
  updateProfile(changes: ProfileChanges): Promise<User>;
  changePassword(currentPassword: string, newPassword: string): Promise<void>;
  listSessions(): Promise<Session[]>;
  revokeSession(id: string): Promise<void>;
  revokeOtherSessions(): Promise<void>;
}
