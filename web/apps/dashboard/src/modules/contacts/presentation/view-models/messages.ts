// Turns the errors of the contacts use cases into what the screens show: message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { fieldErrorMessage, rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  ActiveTenantChangedError,
  ContactDeletedError,
  ContactErasedError,
  ContactMergedError,
  DuplicateClosedError,
  DuplicateContactError,
  DuplicateDeletedContactError,
  type FieldError,
  ForbiddenError,
  InvalidCursorError,
  MergeNotUndoableError,
  MergeOpenConversationError,
  NoActiveTenantError,
  NotFoundError,
  RateLimitedError,
  SameContactError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [ForbiddenError, msg('contacts.errors.forbidden')],
  [NotFoundError, msg('contacts.errors.notFound')],
  [NoActiveTenantError, msg('contacts.errors.noActiveTenant')],
  [ActiveTenantChangedError, msg('contacts.errors.activeTenantChanged')],
  [VersionConflictError, msg('contacts.errors.versionConflict')],
  [DuplicateContactError, msg('contacts.errors.duplicate')],
  [DuplicateDeletedContactError, msg('contacts.errors.duplicateDeleted')],
  [ContactDeletedError, msg('contacts.errors.deleted')],
  [ContactErasedError, msg('contacts.errors.erased')],
  [InvalidCursorError, msg('contacts.errors.invalidCursor')],
  [ContactMergedError, msg('contactMerge.errors.merged')],
  [SameContactError, msg('contactMerge.errors.same')],
  [MergeOpenConversationError, msg('contactMerge.errors.openConversation')],
  [MergeNotUndoableError, msg('contactMerge.errors.notUndoable')],
  [DuplicateClosedError, msg('contactMerge.errors.duplicateClosed')],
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

/** Field → message key of a ValidationError (empty for other errors). */
export function fieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f: FieldError) => [f.field, fieldErrorMessage(f.code)]));
}

/** The other contact that has the email or phone, when the error says which. */
export function duplicateOf(err: unknown): string | null {
  return err instanceof DuplicateContactError ? err.contactId : null;
}
