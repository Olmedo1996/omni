import type { User } from '../../domain/user';
import type { IdentityApiPort, ProfileChanges } from '../../ports/identity-api-port';

export type UpdateProfile = (changes: ProfileChanges) => Promise<User>;

/** Changes name, language or time zone. Rejects with ValidationError. */
export function createUpdateProfile(api: IdentityApiPort): UpdateProfile {
  return (changes) =>
    api.updateProfile(
      changes.displayName === undefined ? changes : { ...changes, displayName: changes.displayName.trim() },
    );
}
