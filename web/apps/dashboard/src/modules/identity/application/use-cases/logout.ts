import type { IdentityApiPort } from '../../ports/identity-api-port';

export type Logout = () => Promise<void>;

export function createLogout(api: IdentityApiPort): Logout {
  return () => api.logout();
}
