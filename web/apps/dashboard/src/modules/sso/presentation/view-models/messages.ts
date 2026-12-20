// Turns the errors of the sign-in calls into what the screens show: message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { fieldErrorMessage, rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  type FieldError,
  ForbiddenError,
  NotFoundError,
  RateLimitedError,
  SsoRuleError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';

const RULES: Record<string, PlainMessageKey> = {
  provider_in_use: msg('sso.errors.provider_in_use'),
  provider_inactive: msg('sso.errors.provider_inactive'),
  provider_address_blocked: msg('sso.errors.provider_address_blocked'),
  provider_unavailable: msg('sso.errors.provider_unavailable'),
  provider_error: msg('sso.errors.provider_error'),
  provider_protocol_error: msg('sso.errors.provider_protocol_error'),
  invalid_domain: msg('sso.errors.invalid_domain'),
  public_domain: msg('sso.errors.public_domain'),
  domain_taken: msg('sso.errors.domain_taken'),
  domain_not_verified: msg('sso.errors.domain_not_verified'),
  would_lock_out: msg('sso.errors.would_lock_out'),
  sso_session_required: msg('sso.errors.sso_session_required'),
  link_taken: msg('sso.errors.link_taken'),
  mfa_required_for_admin: msg('mfa.settings.needsYours'),
};

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [ForbiddenError, msg('sso.errors.forbidden')],
  [NotFoundError, msg('sso.errors.notFound')],
  [VersionConflictError, msg('sso.errors.versionConflict')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error not tied to a field. */
export function errorMessage(err: unknown): Message {
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  if (err instanceof SsoRuleError) return { key: RULES[err.code] ?? msg('common.errors.generic') };
  // Anything else never reached the server.
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

/** Field → message key of a ValidationError (empty for other errors). */
export function fieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f: FieldError) => [f.field, fieldErrorMessage(f.code)]));
}

/** Why a test sign-in or a profile link came back without success (?sso_error=). */
export function returnErrorMessage(code: string): Message {
  if (code === 'access_denied') return { key: msg('sso.errors.access_denied') };
  if (code === 'link_taken') return { key: msg('sso.errors.link_taken') };
  if (code === 'provider_unavailable') return { key: msg('sso.errors.provider_unavailable') };
  return { key: msg('sso.errors.sso_failed') };
}
