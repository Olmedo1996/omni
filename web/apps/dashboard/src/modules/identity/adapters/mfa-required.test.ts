import { customFetch, setMfaEnrollmentRequiredHandler } from '@omni/api-client/custom-fetch';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { installMfaRequiredRedirect } from './mfa-required';

const problem = () =>
  new Response(
    JSON.stringify({ type: 'about:blank', title: 'x', status: 403, code: 'mfa_enrollment_required', instance: '/x' }),
    { status: 403, headers: { 'Content-Type': 'application/problem+json' } },
  );

afterEach(() => {
  vi.unstubAllGlobals();
  setMfaEnrollmentRequiredHandler(null);
});

describe('installMfaRequiredRedirect (spec 0036 §4)', () => {
  it('sends the person to the profile once when a company request needs two-step sign-in', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => problem()),
    );
    const go = vi.fn();
    installMfaRequiredRedirect(go, () => '/inbox');
    await customFetch('/api/v1/tenant');
    await customFetch('/api/v1/tenant');
    expect(go).toHaveBeenCalledTimes(1);
    expect(go).toHaveBeenCalledWith('/settings/profile?mfa=required');
  });

  it('does nothing on the profile, where the setup happens', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => problem()),
    );
    const go = vi.fn();
    installMfaRequiredRedirect(go, () => '/settings/profile');
    await customFetch('/api/v1/tenant');
    expect(go).not.toHaveBeenCalled();
  });
});
