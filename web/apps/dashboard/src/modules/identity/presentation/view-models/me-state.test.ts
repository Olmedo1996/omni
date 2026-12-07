import { describe, expect, it } from 'vitest';

import { toMeState } from './me-state';

describe('toMeState', () => {
  it('is loading while the first request is pending', () => {
    expect(toMeState({ status: 'pending', isFetching: true })).toEqual({ kind: 'loading' });
  });

  it('is ok with the user', () => {
    expect(
      toMeState({
        status: 'success',
        isFetching: false,
        user: {
          id: 'x',
          email: 'dev@omni.local',
          displayName: 'Dev',
          locale: 'es',
          timeZone: 'UTC',
          emailVerified: true,
        },
      }),
    ).toEqual({ kind: 'ok', displayName: 'Dev', email: 'dev@omni.local' });
  });

  it('is unauthenticated without a session', () => {
    expect(toMeState({ status: 'success', isFetching: false, user: null })).toEqual({ kind: 'unauthenticated' });
  });

  it('is an error when the use case fails, and loading while retrying', () => {
    expect(toMeState({ status: 'error', isFetching: false })).toEqual({ kind: 'error' });
    expect(toMeState({ status: 'error', isFetching: true })).toEqual({ kind: 'loading' });
  });
});
