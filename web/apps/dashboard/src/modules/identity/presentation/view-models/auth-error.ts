// Turns the errors of the identity use cases into what the forms show: message keys.

import type { PlainMessageKey } from '@/shared/i18n';
import { type Message, msg } from '@/shared/i18n/message';

import {
  EmailNotVerifiedError,
  InvalidCredentialsError,
  InvalidTokenError,
  RateLimitedError,
  SignupDisabledError,
  UnauthenticatedError,
  ValidationError,
} from '../../domain/errors';

/** "2 minutes", "30 seconds": rounded up, so the user never retries too early. */
export function rateLimitedMessage(seconds: number): Message {
  return seconds < 60
    ? { key: 'common.errors.rateLimitedSeconds', values: { count: seconds } }
    : { key: 'common.errors.rateLimitedMinutes', values: { count: Math.ceil(seconds / 60) } };
}

/** A fetch that never reached the server (offline, DNS, CORS) rejects with a TypeError. */
export const isOffline = (err: unknown) => err instanceof TypeError;

/** Message for an error the form cannot attach to one field. */
export function formErrorMessage(err: unknown): Message {
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  return { key: formErrorKey(err) };
}

function formErrorKey(err: unknown): PlainMessageKey {
  if (err instanceof InvalidCredentialsError) return msg('identity.errors.invalidCredentials');
  if (err instanceof EmailNotVerifiedError) return msg('identity.errors.emailNotVerified');
  if (err instanceof InvalidTokenError) return msg('identity.errors.invalidToken');
  if (err instanceof SignupDisabledError) return msg('identity.errors.signupDisabled');
  if (err instanceof UnauthenticatedError) return msg('common.errors.sessionEnded');
  if (err instanceof ValidationError) return msg('common.errors.checkFields');
  if (isOffline(err)) return msg('common.errors.offline');
  return msg('common.errors.generic');
}

const FIELD_MESSAGES: Record<string, PlainMessageKey> = {
  required: msg('common.fieldErrors.required'),
  too_long: msg('common.fieldErrors.too_long'),
  invalid_email: msg('common.fieldErrors.invalid_email'),
  invalid_locale: msg('common.fieldErrors.invalid_locale'),
  invalid_time_zone: msg('common.fieldErrors.invalid_time_zone'),
  // These two quote a limit, which i18next fills from its default variables.
  password_too_short: 'common.fieldErrors.password_too_short' as PlainMessageKey,
  password_too_long: 'common.fieldErrors.password_too_long' as PlainMessageKey,
  password_too_common: msg('common.fieldErrors.password_too_common'),
  password_equals_email: msg('common.fieldErrors.password_equals_email'),
  invalid_password: msg('common.fieldErrors.invalid_password'),
};

/** Key for a field error code of the backend. */
export function fieldErrorMessage(code: string): PlainMessageKey {
  return FIELD_MESSAGES[code] ?? msg('common.fieldErrors.invalid');
}

/**
 * Field messages of a ValidationError, keyed by the form's field names. `fieldMap` maps contract
 * names (e.g. `display_name`) to form names; unmapped fields are ignored (the form error covers them).
 */
export function toFieldMessages<K extends string>(
  err: unknown,
  fieldMap: Record<string, K>,
): Partial<Record<K, PlainMessageKey>> {
  const out: Partial<Record<K, PlainMessageKey>> = {};
  if (!(err instanceof ValidationError)) return out;
  for (const f of err.fields) {
    const key = fieldMap[f.field];
    if (key && out[key] === undefined) out[key] = fieldErrorMessage(f.code);
  }
  return out;
}
