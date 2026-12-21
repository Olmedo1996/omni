// Turns the errors of the attributes adapter and the client's own checks into message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import type { KeyProblem, ValueProblem } from '../../domain/attribute';
import {
  AttributeLimitError,
  ForbiddenError,
  InvalidFilterError,
  KeyBeingCleanedError,
  KeyTakenError,
  NotFoundError,
  OptionInUseError,
  RateLimitedError,
  ReservedKeyError,
  ValidationError,
  VersionConflictError,
  ViewLimitError,
  ViewNameTakenError,
} from '../../domain/errors';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [KeyTakenError, msg('attributes.errors.keyTaken')],
  [ReservedKeyError, msg('attributes.errors.reservedKey')],
  [KeyBeingCleanedError, msg('attributes.errors.keyBeingCleaned')],
  [AttributeLimitError, msg('attributes.errors.limit')],
  [VersionConflictError, msg('attributes.errors.versionConflict')],
  [ViewNameTakenError, msg('attributes.errors.viewNameTaken')],
  [ViewLimitError, msg('attributes.errors.viewLimit')],
  [InvalidFilterError, msg('attributes.errors.invalidFilter')],
  [ForbiddenError, msg('attributes.errors.forbidden')],
  [NotFoundError, msg('attributes.errors.notFound')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error not tied to a field. */
export function errorMessage(err: unknown): Message {
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  if (err instanceof OptionInUseError) return { key: 'attributes.errors.optionInUse', values: { count: err.count } };
  if (err instanceof InvalidFilterError && err.index >= 0) {
    return { key: 'attributes.filter.invalid', values: { n: err.index + 1 } };
  }
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

const KEY_PROBLEMS: Record<KeyProblem, PlainMessageKey> = {
  required: msg('attributes.keyProblems.required'),
  invalid: msg('attributes.keyProblems.invalid'),
  reserved: msg('attributes.keyProblems.reserved'),
  too_long: msg('attributes.keyProblems.too_long'),
};

export const keyMessage = (p: KeyProblem): PlainMessageKey => KEY_PROBLEMS[p];

const VALUE_PROBLEMS: Record<ValueProblem, PlainMessageKey> = {
  number: msg('attributes.values.number'),
  date: msg('attributes.values.date'),
  link: msg('attributes.values.link'),
  too_long: msg('attributes.values.too_long'),
  option: msg('attributes.values.option'),
};

export const valueMessage = (p: ValueProblem): PlainMessageKey => VALUE_PROBLEMS[p];

/** The message of a failed save of one value: the server names the key and why. */
export function saveValueMessage(err: unknown): Message {
  if (err instanceof ValidationError) {
    return {
      key: err.fields[0]?.code === 'unknown' ? msg('attributes.values.unknown') : msg('attributes.values.invalid'),
    };
  }
  return errorMessage(err);
}

/** Field → message of the backend's ValidationError of a definition (empty for other errors). */
export function definitionFieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  const out: Record<string, PlainMessageKey> = {};
  for (const f of err.fields) {
    const field = f.field.startsWith('options') ? 'options' : f.field;
    if (out[field]) continue;
    if (field === 'key') out.key = f.code === 'reserved' ? KEY_PROBLEMS.reserved : KEY_PROBLEMS.invalid;
    else if (field === 'options') out.options = msg('attributes.errors.listNeedsOption');
    else out[field] = f.code === 'required' ? msg('common.fieldErrors.required') : msg('common.fieldErrors.too_long');
  }
  return out;
}
