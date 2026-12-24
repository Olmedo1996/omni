// Turns the errors of the surveys adapter and the form's checks into message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { msg } from '@/shared/i18n/message';

import type { SettingsProblem } from '../../domain/csat';
import { ForbiddenError, NotFoundError, ValidationError, VersionConflictError } from '../../domain/errors';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [VersionConflictError, msg('csat.errors.versionConflict')],
  [ForbiddenError, msg('csat.errors.forbidden')],
  [NotFoundError, msg('csat.errors.notFound')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

export function errorKey(err: unknown): PlainMessageKey {
  return MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline');
}

/** A field's problem, from the form's own check or the backend's 422. */
export function fieldKey(field: SettingsProblem | string, code: string): PlainMessageKey {
  if (field === 'window' || field === 'window_days') return msg('csat.errors.window');
  if (field === 'message') return msg('csat.errors.messageTooLong');
  if (field === 'tags' && code === 'required') return msg('csat.errors.tagsRequired');
  if (field === 'tags') return msg('csat.errors.tagsTooMany');
  return msg('common.errors.checkFields');
}
