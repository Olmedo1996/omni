// Turns the errors of the replies adapter into what the screens show: message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { fieldErrorMessage, rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  type ActionProblem,
  type FieldError,
  ForbiddenError,
  InvalidActionError,
  KeyReusedError,
  LimitReachedError,
  MacroChangedError,
  NameTakenError,
  NotApplicableError,
  NotFoundError,
  RateLimitedError,
  ShortcutTakenError,
  UnknownVariableError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';
import type { ProblemReason } from '../../domain/reply';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [ForbiddenError, msg('replies.errors.forbidden')],
  [NotFoundError, msg('replies.errors.notFound')],
  [ShortcutTakenError, msg('replies.errors.shortcutTaken')],
  [NameTakenError, msg('replies.errors.nameTaken')],
  [VersionConflictError, msg('replies.errors.versionConflict')],
  [UnknownVariableError, msg('replies.errors.unknownVariable')],
  [InvalidActionError, msg('replies.errors.invalidAction')],
  [LimitReachedError, msg('replies.errors.limitReached')],
  [MacroChangedError, msg('replies.preview.changed')],
  [KeyReusedError, msg('replies.errors.keyReused')],
  [NotApplicableError, msg('replies.preview.notApplicable')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error not tied to a field. */
export function errorMessage(err: unknown): Message {
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

/** Field → message key of a ValidationError (empty for other errors). */
export function fieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f: FieldError) => [f.field, fieldErrorMessage(f.code)]));
}

const PROBLEMS: Record<ProblemReason, PlainMessageKey> = {
  variable_missing: 'replies.problems.variable_missing' as PlainMessageKey,
  forbidden: msg('replies.problems.forbidden'),
  not_assignable: msg('replies.problems.not_assignable'),
  unknown_team: msg('replies.problems.unknown_team'),
  conversation_resolved: msg('replies.problems.conversation_resolved'),
  reply_window_closed: msg('replies.problems.reply_window_closed'),
  contact_blocked: msg('replies.problems.contact_blocked'),
  not_assignee: msg('replies.problems.not_assignee'),
  too_many_tags: msg('replies.problems.too_many_tags'),
  required_attributes_missing: msg('replies.problems.required_attributes_missing'),
  invalid: msg('replies.problems.invalid'),
};

/** Why one action of a macro cannot be applied; `missing` names the variables without a value. */
export function problemMessage(reason: ProblemReason, missing: readonly string[] = []): Message {
  if (reason === 'variable_missing') {
    return { key: 'replies.problems.variable_missing', values: { names: missing.join(', ') || '?' } };
  }
  return { key: PROBLEMS[reason] ?? msg('replies.problems.invalid') };
}

/** The problems of a 422, by action index. */
export function problemsByIndex(err: unknown): Map<number, ActionProblem> {
  return new Map(err instanceof NotApplicableError ? err.problems.map((p) => [p.index, p]) : []);
}
