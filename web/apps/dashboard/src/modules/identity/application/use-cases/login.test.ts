import { describe, expect, it, vi } from 'vitest';

import { InvalidCredentialsError } from '../../domain/errors';
import { DEV_USER, fakeIdentityApi } from './fake-identity-api';
import { createLogin } from './login';
import { createLogout } from './logout';

describe('login', () => {
  it('trims the email and returns the user', async () => {
    const login = vi.fn(async () => DEV_USER);
    await expect(createLogin(fakeIdentityApi({ login }))('  dev@omni.local ', ' pw ')).resolves.toEqual(DEV_USER);
    // The password is sent as typed: spaces are part of it.
    expect(login).toHaveBeenCalledWith('dev@omni.local', ' pw ');
  });

  it('passes domain errors through', async () => {
    const api = fakeIdentityApi({ login: () => Promise.reject(new InvalidCredentialsError()) });
    await expect(createLogin(api)('a@b.c', 'x')).rejects.toBeInstanceOf(InvalidCredentialsError);
  });
});

describe('logout', () => {
  it('closes the session through the port', async () => {
    const logout = vi.fn(async () => {});
    await createLogout(fakeIdentityApi({ logout }))();
    expect(logout).toHaveBeenCalledOnce();
  });
});
