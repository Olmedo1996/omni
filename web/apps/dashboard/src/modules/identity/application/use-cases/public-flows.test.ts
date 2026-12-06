import { describe, expect, it, vi } from 'vitest';

import { InvalidTokenError } from '../../domain/errors';
import { fakeIdentityApi } from './fake-identity-api';
import { createForgotPassword } from './forgot-password';
import { createResendVerification } from './resend-verification';
import { createResetPassword } from './reset-password';
import { createSignup } from './signup';
import { createVerifyEmail } from './verify-email';

describe('public identity flows', () => {
  it('signup trims email and name but never the password', async () => {
    const signup = vi.fn(async () => {});
    await createSignup(fakeIdentityApi({ signup }))({
      email: ' ana@x.io ',
      displayName: ' Ana ',
      password: ' secret ',
      timeZone: 'Europe/Madrid',
    });
    expect(signup).toHaveBeenCalledWith({
      email: 'ana@x.io',
      displayName: 'Ana',
      password: ' secret ',
      timeZone: 'Europe/Madrid',
    });
  });

  it('resend and forgot trim the email', async () => {
    const resendVerification = vi.fn(async () => {});
    const forgotPassword = vi.fn(async () => {});
    const api = fakeIdentityApi({ resendVerification, forgotPassword });
    await createResendVerification(api)(' a@b.c ');
    await createForgotPassword(api)(' a@b.c ');
    expect(resendVerification).toHaveBeenCalledWith('a@b.c');
    expect(forgotPassword).toHaveBeenCalledWith('a@b.c');
  });

  it('verify and reset pass the token through and keep domain errors', async () => {
    const api = fakeIdentityApi({
      verifyEmail: () => Promise.reject(new InvalidTokenError()),
      resetPassword: vi.fn(async () => {}),
    });
    await expect(createVerifyEmail(api)('t')).rejects.toBeInstanceOf(InvalidTokenError);
    await createResetPassword(api)('t', 'new-password-123');
    expect(api.resetPassword).toHaveBeenCalledWith('t', 'new-password-123');
  });
});
