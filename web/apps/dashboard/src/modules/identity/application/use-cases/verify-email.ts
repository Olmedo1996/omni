import type { IdentityApiPort } from '../../ports/identity-api-port';

export type VerifyEmail = (token: string) => Promise<void>;

/** Confirms the email with the link token. Rejects with InvalidTokenError. */
export function createVerifyEmail(api: IdentityApiPort): VerifyEmail {
  return (token) => api.verifyEmail(token);
}
