import type { IdentityApiPort } from '../../ports/identity-api-port';

export type ResetPassword = (token: string, password: string) => Promise<void>;

/**
 * Sets a new password with the link token and closes every session of the user.
 * Rejects with InvalidTokenError or ValidationError (password rules).
 */
export function createResetPassword(api: IdentityApiPort): ResetPassword {
  return (token, password) => api.resetPassword(token, password);
}
