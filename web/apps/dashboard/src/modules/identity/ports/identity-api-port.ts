import type { User } from '../domain/user';

/** What the identity use cases need from the backend. Adapters implement it; tests fake it. */
export interface IdentityApiPort {
  /** The signed-in user, or `null` when there is no valid session (401). Throws on any other failure. */
  getCurrentUser(): Promise<User | null>;
}
