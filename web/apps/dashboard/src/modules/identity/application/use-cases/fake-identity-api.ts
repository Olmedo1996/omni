import type { User } from '../../domain/user';
import type { IdentityApiPort } from '../../ports/identity-api-port';

/** The development user (spec 0001), for tests. */
export const DEV_USER: User = {
  id: 'u1',
  email: 'dev@omni.local',
  displayName: 'Dev',
  locale: 'es',
  timeZone: 'UTC',
  emailVerified: true,
};

const notFaked = (name: string) => () => Promise.reject(new Error(`${name} not faked`));

/** A port whose methods reject unless the test overrides them. Only for tests. */
export function fakeIdentityApi(overrides: Partial<IdentityApiPort> = {}): IdentityApiPort {
  return {
    getCurrentUser: notFaked('getCurrentUser'),
    login: notFaked('login'),
    logout: notFaked('logout'),
    signup: notFaked('signup'),
    verifyEmail: notFaked('verifyEmail'),
    resendVerification: notFaked('resendVerification'),
    forgotPassword: notFaked('forgotPassword'),
    resetPassword: notFaked('resetPassword'),
    updateProfile: notFaked('updateProfile'),
    changePassword: notFaked('changePassword'),
    listSessions: notFaked('listSessions'),
    revokeSession: notFaked('revokeSession'),
    revokeOtherSessions: notFaked('revokeOtherSessions'),
    ...overrides,
  };
}
