import { describe, expect, it, vi } from 'vitest';

import type { Session } from '../../domain/session';
import { createChangePassword } from './change-password';
import { DEV_USER, fakeIdentityApi } from './fake-identity-api';
import { createListSessions, createRevokeOtherSessions, createRevokeSession } from './sessions';
import { createUpdateProfile } from './update-profile';

const session = (id: string, lastSeen: string, current = false): Session => ({
  id,
  createdAt: new Date('2026-12-01T00:00:00Z'),
  lastSeenAt: new Date(lastSeen),
  current,
});

describe('profile', () => {
  it('trims the display name and sends only what changed', async () => {
    const updateProfile = vi.fn(async () => DEV_USER);
    const update = createUpdateProfile(fakeIdentityApi({ updateProfile }));
    await update({ displayName: ' Dev ' });
    await update({ locale: 'en' });
    expect(updateProfile.mock.calls).toEqual([[{ displayName: 'Dev' }], [{ locale: 'en' }]]);
  });

  it('changes the password through the port', async () => {
    const changePassword = vi.fn(async () => {});
    await createChangePassword(fakeIdentityApi({ changePassword }))('old', 'new-password-1');
    expect(changePassword).toHaveBeenCalledWith('old', 'new-password-1');
  });
});

describe('sessions', () => {
  it('lists the current session first, then the most recent', async () => {
    const api = fakeIdentityApi({
      listSessions: async () => [
        session('old', '2026-12-02T00:00:00Z'),
        session('me', '2026-12-01T00:00:00Z', true),
        session('new', '2026-12-05T00:00:00Z'),
      ],
    });
    expect((await createListSessions(api)()).map((s) => s.id)).toEqual(['me', 'new', 'old']);
  });

  it('revokes one or the others', async () => {
    const revokeSession = vi.fn(async () => {});
    const revokeOtherSessions = vi.fn(async () => {});
    const api = fakeIdentityApi({ revokeSession, revokeOtherSessions });
    await createRevokeSession(api)('s1');
    await createRevokeOtherSessions(api)();
    expect(revokeSession).toHaveBeenCalledWith('s1');
    expect(revokeOtherSessions).toHaveBeenCalledOnce();
  });
});
