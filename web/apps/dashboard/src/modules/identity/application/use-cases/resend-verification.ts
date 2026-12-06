import type { IdentityApiPort } from '../../ports/identity-api-port';

export type ResendVerification = (email: string) => Promise<void>;

/** Sends a new confirmation link. Same answer for any email (no enumeration). */
export function createResendVerification(api: IdentityApiPort): ResendVerification {
  return (email) => api.resendVerification(email.trim());
}
