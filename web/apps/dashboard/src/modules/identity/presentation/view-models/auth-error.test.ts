import { describe, expect, it } from 'vitest';

import { EmailNotVerifiedError, InvalidCredentialsError, RateLimitedError, ValidationError } from '../../domain/errors';
import { fieldErrorMessage, formErrorMessage, rateLimitedMessage, toFieldMessages } from './auth-error';

describe('formErrorMessage', () => {
  it('names the problem of each domain error', () => {
    expect(formErrorMessage(new InvalidCredentialsError())).toEqual({ key: 'identity.errors.invalidCredentials' });
    expect(formErrorMessage(new EmailNotVerifiedError())).toEqual({ key: 'identity.errors.emailNotVerified' });
    expect(formErrorMessage(new RateLimitedError(120))).toEqual({
      key: 'common.errors.rateLimitedMinutes',
      values: { count: 2 },
    });
  });

  it('says offline for a network failure and something generic otherwise', () => {
    expect(formErrorMessage(new TypeError('Failed to fetch'))).toEqual({ key: 'common.errors.offline' });
    expect(formErrorMessage(new Error('boom'))).toEqual({ key: 'common.errors.generic' });
  });
});

describe('rateLimitedMessage', () => {
  it.each([
    [1, 'Seconds', 1],
    [30, 'Seconds', 30],
    [60, 'Minutes', 1],
    [61, 'Minutes', 2],
  ])('%i seconds → %s %i', (secs, unit, count) => {
    expect(rateLimitedMessage(secs)).toEqual({ key: `common.errors.rateLimited${unit}`, values: { count } });
  });
});

it('fieldErrorMessage falls back for unknown codes', () => {
  expect(fieldErrorMessage('password_too_common')).toBe('common.fieldErrors.password_too_common');
  expect(fieldErrorMessage('whatever')).toBe('common.fieldErrors.invalid');
});

it('toFieldMessages maps contract fields to form fields', () => {
  const err = new ValidationError([
    { field: 'display_name', code: 'too_long' },
    { field: 'password', code: 'password_too_common' },
    { field: 'unknown', code: 'required' },
  ]);
  expect(toFieldMessages(err, { display_name: 'displayName', password: 'password' })).toEqual({
    displayName: 'common.fieldErrors.too_long',
    password: 'common.fieldErrors.password_too_common',
  });
  expect(toFieldMessages(new Error('x'), { password: 'password' })).toEqual({});
});
