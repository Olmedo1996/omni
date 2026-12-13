// Turns the errors of the teams use cases into what the screens show: message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { fieldErrorMessage, rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  type FieldError,
  ForbiddenError,
  InvalidMemberError,
  NotFoundError,
  RateLimitedError,
  TeamLimitReachedError,
  TeamNameTakenError,
  ValidationError,
} from '../../domain/errors';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [ForbiddenError, msg('teams.errors.forbidden')],
  [NotFoundError, msg('teams.errors.notFound')],
  [TeamNameTakenError, msg('teams.errors.nameTaken')],
  [TeamLimitReachedError, msg('teams.errors.limitReached')],
  [InvalidMemberError, msg('teams.errors.invalidMember')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error not tied to a field. */
export function errorMessage(err: unknown): Message {
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  // Anything else never reached the server.
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

/** Field → message key of a ValidationError (empty for other errors). Fields are `name` and `description`. */
export function fieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f: FieldError) => [f.field, fieldErrorMessage(f.code)]));
}
