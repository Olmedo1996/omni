import { describe, expect, it } from 'vitest';

import { toMeState } from './meState';

describe('toMeState', () => {
  it('is loading while the first request is pending', () => {
    expect(toMeState({ status: 'pending', isFetching: true })).toEqual({ kind: 'loading' });
  });

  it('is ok with the user on 200', () => {
    expect(
      toMeState({
        status: 'success',
        isFetching: false,
        response: { status: 200, data: { id: 'x', email: 'dev@omni.local', display_name: 'Dev' } },
      }),
    ).toEqual({ kind: 'ok', displayName: 'Dev', email: 'dev@omni.local' });
  });

  it('is unauthenticated on 401', () => {
    expect(
      toMeState({ status: 'success', isFetching: false, response: { status: 401, data: { status: 401 } } }),
    ).toEqual({ kind: 'unauthenticated' });
  });

  it.each([503, 500, 502])('is an error on %i', (status) => {
    expect(toMeState({ status: 'success', isFetching: false, response: { status, data: {} } })).toEqual({
      kind: 'error',
    });
  });

  it('is an error on a 200 with an unexpected body', () => {
    expect(toMeState({ status: 'success', isFetching: false, response: { status: 200, data: {} } })).toEqual({
      kind: 'error',
    });
  });

  it('is an error on a network failure, and loading while retrying', () => {
    expect(toMeState({ status: 'error', isFetching: false })).toEqual({ kind: 'error' });
    expect(toMeState({ status: 'error', isFetching: true })).toEqual({ kind: 'loading' });
  });
});
