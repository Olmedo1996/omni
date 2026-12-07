import { describe, expect, it } from 'vitest';

import { EmailNotVerifiedError, InvalidCredentialsError, RateLimitedError, ValidationError } from '../../domain/errors';
import { fieldErrorMessage, formErrorMessage, toFieldMessages, waitText } from './auth-error';

describe('formErrorMessage', () => {
  it('names the problem of each domain error', () => {
    expect(formErrorMessage(new InvalidCredentialsError())).toMatch(/no son correctos/);
    expect(formErrorMessage(new EmailNotVerifiedError())).toMatch(/Confirma tu email/);
    expect(formErrorMessage(new RateLimitedError(120))).toBe('Demasiados intentos. Vuelve a intentarlo en 2 minutos.');
  });

  it('says offline for a network failure and something generic otherwise', () => {
    expect(formErrorMessage(new TypeError('Failed to fetch'))).toMatch(/Sin conexión/);
    expect(formErrorMessage(new Error('boom'))).toMatch(/Algo salió mal/);
  });
});

describe('waitText', () => {
  it.each([
    [1, '1 segundo'],
    [30, '30 segundos'],
    [60, '1 minuto'],
    [61, '2 minutos'],
  ])('%i seconds → %s', (secs, want) => {
    expect(waitText(secs)).toBe(want);
  });
});

it('fieldErrorMessage falls back for unknown codes', () => {
  expect(fieldErrorMessage('password_too_common')).toMatch(/común/);
  expect(fieldErrorMessage('whatever')).toBe('Valor no válido.');
});

it('toFieldMessages maps contract fields to form fields', () => {
  const err = new ValidationError([
    { field: 'display_name', code: 'too_long' },
    { field: 'password', code: 'password_too_common' },
    { field: 'unknown', code: 'required' },
  ]);
  expect(toFieldMessages(err, { display_name: 'displayName', password: 'password' })).toEqual({
    displayName: 'Es demasiado largo.',
    password: 'Es una contraseña demasiado común. Elige otra.',
  });
  expect(toFieldMessages(new Error('x'), { password: 'password' })).toEqual({});
});
