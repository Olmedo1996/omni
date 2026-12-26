// Turns the errors of the tenancy use cases into what the screens show: message keys.

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { fieldErrorMessage, rateLimitedMessage } from '@/shared/i18n/errors';
import { type Message, msg } from '@/shared/i18n/message';

import {
  AccountExistsError,
  ActiveTenantChangedError,
  AlreadyMemberError,
  EmailMismatchError,
  EmailNotVerifiedError,
  type FieldError,
  ForbiddenError,
  InvalidInvitationError,
  InvalidSetupCodeError,
  InvitationNotPendingError,
  InvitationPendingError,
  LastAdminError,
  MfaOtherCompaniesError,
  NoActiveTenantError,
  NotFoundError,
  RateLimitedError,
  RoleLimitError,
  RoleNameTakenError,
  SetupDoneError,
  TenantCreationDisabledError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';

const MESSAGES: [new () => Error, PlainMessageKey][] = [
  [LastAdminError, msg('tenancy.errors.lastAdmin')],
  [MfaOtherCompaniesError, msg('mfa.members.otherCompanies')],
  [VersionConflictError, msg('tenancy.errors.versionConflict')],
  [AlreadyMemberError, msg('tenancy.errors.alreadyMember')],
  [InvitationPendingError, msg('tenancy.errors.invitationPending')],
  [InvitationNotPendingError, msg('tenancy.errors.invitationNotPending')],
  [InvalidInvitationError, msg('tenancy.errors.invalidInvitation')],
  [EmailMismatchError, msg('tenancy.errors.emailMismatch')],
  [AccountExistsError, msg('tenancy.errors.accountExists')],
  [TenantCreationDisabledError, msg('tenancy.errors.creationDisabled')],
  [EmailNotVerifiedError, msg('tenancy.errors.emailNotVerified')],
  [InvalidSetupCodeError, msg('tenancy.errors.invalidSetupCode')],
  [SetupDoneError, msg('tenancy.errors.setupDone')],
  [RoleNameTakenError, msg('roles.errors.nameTaken')],
  [RoleLimitError, msg('roles.errors.limit')],
  [ForbiddenError, msg('tenancy.errors.forbidden')],
  [NotFoundError, msg('tenancy.errors.notFound')],
  [NoActiveTenantError, msg('tenancy.errors.noActiveTenant')],
  [ActiveTenantChangedError, msg('tenancy.errors.activeTenantChanged')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError as unknown as new () => Error, msg('common.errors.checkFields')],
  [ApiError as unknown as new () => Error, msg('common.errors.generic')],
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
