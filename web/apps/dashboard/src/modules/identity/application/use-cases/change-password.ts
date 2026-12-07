import type { IdentityApiPort } from '../../ports/identity-api-port';

export type ChangePassword = (currentPassword: string, newPassword: string) => Promise<void>;

/**
 * Sets a new password and closes every other session (this one stays). Rejects with
 * ValidationError (`current_password: invalid_password` or password rules) or RateLimitedError.
 */
export function createChangePassword(api: IdentityApiPort): ChangePassword {
  return (currentPassword, newPassword) => api.changePassword(currentPassword, newPassword);
}
