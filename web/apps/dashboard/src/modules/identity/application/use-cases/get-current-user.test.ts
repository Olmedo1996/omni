import { describe, expect, it } from 'vitest';

import type { User } from '../../domain/user';
import type { IdentityApiPort } from '../../ports/identity-api-port';
import { createGetCurrentUser } from './get-current-user';

// A use case is tested with a fake port: no HTTP, no React.
function fakeApi(result: User | null): IdentityApiPort {
  return { getCurrentUser: async () => result };
}

describe('getCurrentUser', () => {
  it('returns the user from the port', async () => {
    const user = { id: 'u1', email: 'dev@omni.local', displayName: 'Dev' };
    await expect(createGetCurrentUser(fakeApi(user))()).resolves.toEqual(user);
  });

  it('returns null when there is no session', async () => {
    await expect(createGetCurrentUser(fakeApi(null))()).resolves.toBeNull();
  });
});
