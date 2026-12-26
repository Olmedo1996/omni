// Turns the errors of the reminders adapter and the form's checks into message keys.

import { UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { msg } from '@/shared/i18n/message';

import {
  ReminderLimitError,
  ReminderNotFoundError,
  ReminderPersonError,
  ReminderValidationError,
} from '../../domain/errors';
import type { DueProblem } from '../../domain/reminder';

export function dueKey(p: DueProblem | string): PlainMessageKey | undefined {
  if (p === 'too_soon') return msg('reminders.errors.tooSoon');
  if (p === 'too_late') return msg('reminders.errors.tooLate');
  return undefined;
}

export function errorKey(err: unknown): PlainMessageKey {
  if (err instanceof ReminderValidationError) {
    const due = err.fields.find((f) => f.field === 'due_at');
    if (due) return dueKey(due.code) ?? msg('reminders.errors.generic');
    if (err.fields.some((f) => f.field === 'note')) return msg('reminders.errors.noteTooLong');
    return msg('common.errors.checkFields');
  }
  if (err instanceof ReminderLimitError) return msg('reminders.errors.limit');
  if (err instanceof ReminderPersonError) return msg('reminders.errors.person');
  if (err instanceof ReminderNotFoundError) return msg('reminders.errors.notFound');
  if (err instanceof UnauthenticatedError) return msg('common.errors.sessionEnded');
  return msg('reminders.errors.generic');
}
