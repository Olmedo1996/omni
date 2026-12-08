// Turns the errors of the identity use cases into what the forms show: message keys.

import type { PlainMessageKey } from '@/shared/i18n';
import { fieldErrorMessage, rateLimitedMessage } from '@/shared/i18n/errors';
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

/** A fetch that never reached the server (offline, DNS, CORS) rejects with a TypeError. */
export const isOffline = (err: unknown) => err instanceof TypeError;

export { fieldErrorMessage, rateLimitedMessage };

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
