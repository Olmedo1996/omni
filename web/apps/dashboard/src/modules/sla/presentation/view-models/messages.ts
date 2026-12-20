// Turns the errors of the SLA adapter and the form's checks into message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  ConversationResolvedError,
  ForbiddenError,
  NameTakenError,
  NotFoundError,
  PolicyArchivedError,
  RateLimitedError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';
import type { FieldProblem } from '../../domain/sla';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [NameTakenError, msg('sla.errors.nameTaken')],
  [VersionConflictError, msg('sla.errors.versionConflict')],
  [PolicyArchivedError, msg('sla.errors.archived')],
  [ConversationResolvedError, msg('sla.errors.resolved')],
  [ForbiddenError, msg('sla.errors.forbidden')],
  [NotFoundError, msg('sla.errors.notFound')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error not tied to a field. */
export function errorMessage(err: unknown): Message {
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

/** The message of a field's problem: the name and description use the shared ones, the targets their own. */
export function fieldMessage(field: string, problem: FieldProblem | string): PlainMessageKey {
  if (field === 'targets') return msg('sla.fields.targetsRequired');
  if (field.endsWith('_seconds')) return msg('sla.fields.targetInvalid');
  return problem === 'required' ? msg('common.fieldErrors.required') : msg('common.fieldErrors.too_long');
}

/** Field → message of the backend's ValidationError (empty for other errors). */
export function serverFieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f) => [f.field, fieldMessage(f.field, f.code)]));
}
