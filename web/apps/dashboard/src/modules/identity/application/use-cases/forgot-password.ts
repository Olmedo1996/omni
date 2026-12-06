import type { IdentityApiPort } from '../../ports/identity-api-port';

export type ForgotPassword = (email: string) => Promise<void>;

/** Sends a reset link if the account exists. Same answer for any email (no enumeration). */
export function createForgotPassword(api: IdentityApiPort): ForgotPassword {
  return (email) => api.forgotPassword(email.trim());
}
