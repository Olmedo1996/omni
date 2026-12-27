// Turns the errors of the automations adapter into what the screens show: message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  ForbiddenError,
  InvalidOrderError,
  LimitReachedError,
  NameTakenError,
  NotFoundError,
  RateLimitedError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [ForbiddenError, msg('automations.errors.forbidden')],
  [NotFoundError, msg('automations.errors.notFound')],
  [NameTakenError, msg('automations.errors.nameTaken')],
  [VersionConflictError, msg('automations.errors.versionConflict')],
  [LimitReachedError, msg('automations.errors.limitReached')],
  [InvalidOrderError, msg('automations.errors.invalidOrder')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error; a validation names the first problem of the rule. */
export function errorMessage(err: unknown): Message {
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  if (err instanceof ValidationError) {
    const codes = err.fields.map((f) => f.code);
    if (codes.includes('unknown_variable')) return { key: msg('automations.errors.unknownVariable') };
    if (codes.includes('unknown_reference')) return { key: msg('automations.errors.unknownReference') };
    if (codes.includes('unknown_policy')) return { key: msg('automations.errors.unknownPolicy') };
    if (codes.includes('unknown_flow')) return { key: msg('automations.errors.unknownFlow') };
    if (err.fields.some((f) => f.field === 'name')) return { key: msg('common.errors.checkFields') };
    return { key: msg('automations.errors.invalidRule') };
  }
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

/** Whether the error is about the name, to show it under that field. */
export const nameInvalid = (err: unknown) =>
  err instanceof ValidationError && err.fields.some((f) => f.field === 'name');
