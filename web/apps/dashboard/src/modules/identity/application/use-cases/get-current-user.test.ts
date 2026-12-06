import { describe, expect, it } from 'vitest';

import { DEV_USER, fakeIdentityApi } from './fake-identity-api';
import { createGetCurrentUser } from './get-current-user';

// A use case is tested with a fake port: no HTTP, no React.
describe('getCurrentUser', () => {
  it('returns the user from the port', async () => {
    const api = fakeIdentityApi({ getCurrentUser: async () => DEV_USER });
    await expect(createGetCurrentUser(api)()).resolves.toEqual(DEV_USER);
  });

  it('returns null when there is no session', async () => {
    const api = fakeIdentityApi({ getCurrentUser: async () => null });
    await expect(createGetCurrentUser(api)()).resolves.toBeNull();
  });
});
