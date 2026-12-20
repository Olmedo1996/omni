// Turns the errors of the inboxes use cases into what the screens show: message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { fieldErrorMessage, rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  ActiveTenantChangedError,
  AlreadyActiveError,
  AlreadyConnectedError,
  CapabilityUnsupportedError,
  CheckTooSoonError,
  CredentialsMissingPermissionError,
  CredentialsRejectedError,
  ExternalIdInUseError,
  ExternalIdMismatchError,
  type FieldError,
  ForbiddenError,
  InboxArchivedError,
  InboxLimitReachedError,
  InboxNameTakenError,
  InvalidMemberError,
  MailboxRejectedError,
  NoActiveTenantError,
  NotConnectedError,
  NotFoundError,
  PhoneNotInAccountError,
  ProviderUnavailableError,
  RateLimitedError,
  ReceiptNotReplayableError,
  StaleConnectionError,
  UnknownProviderError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [ForbiddenError, msg('inboxes.errors.forbidden')],
  [NotFoundError, msg('inboxes.errors.notFound')],
  [NoActiveTenantError, msg('inboxes.errors.noActiveTenant')],
  [ActiveTenantChangedError, msg('inboxes.errors.activeTenantChanged')],
  [VersionConflictError, msg('inboxes.errors.versionConflict')],
  [InboxNameTakenError, msg('inboxes.errors.nameTaken')],
  [InboxArchivedError, msg('inboxes.errors.archived')],
  [AlreadyActiveError, msg('inboxes.errors.alreadyActive')],
  [AlreadyConnectedError, msg('inboxes.errors.alreadyConnected')],
  [ExternalIdInUseError, msg('inboxes.errors.accountInUse')],
  [UnknownProviderError, msg('inboxes.errors.unknownProvider')],
  [InvalidMemberError, msg('inboxes.errors.invalidMember')],
  [CredentialsRejectedError, msg('inboxes.errors.credentialsRejected')],
  [InboxLimitReachedError, msg('inboxes.errors.limitReached')],
  [ExternalIdMismatchError, msg('inboxes.errors.accountMismatch')],
  [ProviderUnavailableError, msg('inboxes.errors.providerUnavailable')],
  [ReceiptNotReplayableError, msg('inboxes.errors.receiptNotReplayable')],
  [PhoneNotInAccountError, msg('inboxes.errors.phoneNotInAccount')],
  [CredentialsMissingPermissionError, msg('inboxes.errors.missingPermission')],
  [NotConnectedError, msg('inboxes.errors.notConnected')],
  [CapabilityUnsupportedError, msg('inboxes.errors.capabilityUnsupported')],
  [StaleConnectionError, msg('inboxes.errors.staleConnection')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error not tied to a field. */
export function errorMessage(err: unknown): Message {
  if (err instanceof MailboxRejectedError) return { key: `inboxes.errors.mailbox.${err.reason}` };
  if (err instanceof RateLimitedError) return rateLimitedMessage(err.retryAfterSeconds);
  if (err instanceof CheckTooSoonError) {
    return { key: 'inboxHealth.checkTooSoon', values: { count: err.retryAfterSeconds } };
  }
  // Anything else never reached the server.
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

/** Field → message key of a ValidationError (empty for other errors). Names are `name`, `config.x`, `credentials.x`. */
export function fieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f: FieldError) => [f.field, fieldErrorMessage(f.code)]));
}

/** The inbox that already has the account, when the error says which. */
export function existingInboxId(err: unknown): string | null {
  return err instanceof AlreadyConnectedError ? err.inboxId : null;
}
