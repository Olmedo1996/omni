import type { User } from '../../domain/user';
import type { IdentityApiPort } from '../../ports/identity-api-port';

export type GetCurrentUser = () => Promise<User | null>;

export function createGetCurrentUser(api: IdentityApiPort): GetCurrentUser {
  return () => api.getCurrentUser();
}
