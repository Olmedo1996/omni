import type { User } from '../../domain/user';
import type { IdentityApiPort } from '../../ports/identity-api-port';

export type Login = (email: string, password: string) => Promise<User>;

/** Opens a session. Rejects with InvalidCredentialsError, EmailNotVerifiedError or RateLimitedError. */
export function createLogin(api: IdentityApiPort): Login {
  return (email, password) => api.login(email.trim(), password);
}
