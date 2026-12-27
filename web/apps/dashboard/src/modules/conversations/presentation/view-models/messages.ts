import type { TFunction } from 'i18next';

import {
  AlreadyClaimedError,
  AttachmentNotAvailableError,
  AttachmentNotReadyError,
  AttachmentNotSupportedError,
  AttachmentTooLargeError,
  AttachmentTypeNotAllowedError,
  ChannelError,
  CommentError,
  ForbiddenError,
  InvalidMessageError,
  InvalidTagsError,
  MessageChangeError,
  NewMessagesError,
  NotAssignableError,
  NotAssigneeError,
  OptionsError,
  RateLimitedError,
  ReplyToNotFoundError,
  ReplyWindowClosedError,
  RequiredAttributesMissingError,
  StorageUnavailableError,
  TemplateNotFoundError,
  TemplateVariablesError,
  UnknownTeamError,
  VersionConflictError,
} from '../../domain/errors';

/** The text the person reads for a failed action. */
export function errorMessage(t: TFunction, err: unknown): string {
  if (err instanceof AlreadyClaimedError) return t('conversations.errors.alreadyClaimed');
  if (err instanceof NewMessagesError) return t('conversations.errors.newMessages');
  if (err instanceof NotAssigneeError) return t('conversations.errors.notAssignee');
  if (err instanceof ForbiddenError) return t('conversations.errors.forbidden');
  if (err instanceof VersionConflictError) return t('conversations.errors.versionConflict');
  if (err instanceof RequiredAttributesMissingError) return t('conversations.errors.requiredAttributes');
  if (err instanceof NotAssignableError) return t('conversations.errors.notAssignable');
  if (err instanceof InvalidTagsError) return t('conversations.errors.invalidTags');
  if (err instanceof UnknownTeamError) return t('conversations.errors.unknownTeam');
  if (err instanceof ReplyToNotFoundError) return t('conversations.errors.replyToNotFound');
  if (err instanceof MessageChangeError) return t(`conversations.changes.errors.${err.reason}`);
  if (err instanceof CommentError) return t(`comments.errors.${err.reason}`);
  if (err instanceof OptionsError) return t(`options.errors.${err.reason}`);
  if (err instanceof ReplyWindowClosedError) return t('conversations.errors.replyWindowClosed');
  if (err instanceof TemplateNotFoundError) return t('conversations.errors.templateNotFound');
  if (err instanceof TemplateVariablesError) return t('conversations.errors.templateVariables');
  if (err instanceof InvalidMessageError) return t('conversations.errors.invalidMessage');
  if (err instanceof AttachmentNotAvailableError) return t('conversations.errors.attachmentNotAvailable');
  if (err instanceof AttachmentNotReadyError) return t('conversations.errors.attachmentNotReady');
  if (err instanceof AttachmentNotSupportedError) return t('conversations.errors.attachmentNotSupported');
  if (err instanceof AttachmentTooLargeError) return t('conversations.errors.attachmentTooLarge');
  if (err instanceof AttachmentTypeNotAllowedError) return t('conversations.errors.attachmentTypeNotAllowed');
  if (err instanceof StorageUnavailableError) return t('conversations.errors.storageUnavailable');
  if (err instanceof ChannelError) {
    switch (err.reason) {
      case 'credentials_invalid':
        return t('conversations.errors.credentialsInvalid');
      case 'not_connected':
        return t('conversations.errors.notConnected');
      case 'provider_unavailable':
        return t('conversations.errors.providerUnavailable');
      case 'capability_unsupported':
        return t('conversations.errors.capabilityUnsupported');
    }
  }
  if (err instanceof RateLimitedError) return t('conversations.errors.rateLimited', { seconds: err.retryAfterSeconds });
  return t('conversations.errors.generic');
}
