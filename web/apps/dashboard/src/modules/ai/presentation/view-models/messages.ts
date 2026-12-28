// Turns the errors of the AI adapter into messages.

import type { TFunction } from 'i18next';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { msg } from '@/shared/i18n/message';

import type { FailureReason } from '../../domain/ai';
import {
  ActionNameTakenError,
  BudgetReachedError,
  DailyLimitError,
  DisabledError,
  ForbiddenError,
  ModelTakenError,
  NameTakenError,
  NotConfiguredError,
  NotFoundError,
  ProviderFailedError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [NotConfiguredError, msg('ai.errors.notConfigured')],
  [DisabledError, msg('ai.errors.disabled')],
  [BudgetReachedError, msg('ai.errors.budget')],
  [DailyLimitError, msg('ai.errors.daily')],
  [NameTakenError, msg('ai.errors.nameTaken')],
  [ActionNameTakenError, msg('ai.errors.actionNameTaken')],
  [ModelTakenError, msg('ai.errors.modelTaken')],
  [VersionConflictError, msg('ai.errors.versionConflict')],
  [ForbiddenError, msg('ai.errors.forbidden')],
  [NotFoundError, msg('ai.errors.notFound')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

type T = TFunction;

/** The words of a provider's failure, as a clause. */
export function reasonText(t: T, r: FailureReason | null): string {
  return t(`ai.reasons.${r ?? 'unavailable'}` as const);
}

/** The text of an error not tied to a field. */
export function errorText(t: T, err: unknown): string {
  if (err instanceof ProviderFailedError) return t('ai.errors.provider', { reason: reasonText(t, err.reason) });
  if (err instanceof ValidationError && err.fields.some((f) => f.field === 'conversation')) {
    return t('ai.errors.emptyConversation');
  }
  return t(MESSAGES.find(([type]) => err instanceof type)?.[1] ?? 'common.errors.offline');
}

/** Field → message key of the backend's ValidationError (empty for other errors). */
export function serverFieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(
    err.fields.map((f) => [
      f.field,
      f.code === 'required' ? msg('common.fieldErrors.required') : msg('common.errors.checkFields'),
    ]),
  );
}
