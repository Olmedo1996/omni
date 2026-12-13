import type { TFunction } from 'i18next';

import {
  AlreadyClaimedError,
  ForbiddenError,
  InvalidTagsError,
  NewMessagesError,
  NotAssignableError,
  NotAssigneeError,
  RateLimitedError,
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
  if (err instanceof NotAssignableError) return t('conversations.errors.notAssignable');
  if (err instanceof InvalidTagsError) return t('conversations.errors.invalidTags');
  if (err instanceof UnknownTeamError) return t('conversations.errors.unknownTeam');
  if (err instanceof RateLimitedError) return t('conversations.errors.rateLimited', { seconds: err.retryAfterSeconds });
  return t('conversations.errors.generic');
}
