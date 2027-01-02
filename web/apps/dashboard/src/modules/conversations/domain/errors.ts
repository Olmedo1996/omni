/** Someone else owns the conversation now (409 already_claimed). */
export class AlreadyClaimedError extends Error {
  constructor() {
    super('already claimed');
    this.name = 'AlreadyClaimedError';
  }
}

/** The contact wrote after the last message the composer had seen (409 new_messages). */
export class NewMessagesError extends Error {
  constructor() {
    super('new messages');
    this.name = 'NewMessagesError';
  }
}

/** Only the owner can answer a conversation of an assignee-only inbox (403 not_assignee). */
export class NotAssigneeError extends Error {
  constructor() {
    super('not assignee');
    this.name = 'NotAssigneeError';
  }
}

export class ForbiddenError extends Error {
  constructor() {
    super('forbidden');
    this.name = 'ForbiddenError';
  }
}

export class NotFoundError extends Error {
  constructor() {
    super('not found');
    this.name = 'NotFoundError';
  }
}

/** The conversation changed since it was read (409 version_conflict). */
export class VersionConflictError extends Error {
  constructor() {
    super('version conflict');
    this.name = 'VersionConflictError';
  }
}

/** The person chosen cannot take the conversation (422 not_assignable). */
export class NotAssignableError extends Error {
  constructor() {
    super('not assignable');
    this.name = 'NotAssignableError';
  }
}

export class RateLimitedError extends Error {
  readonly retryAfterSeconds: number;
  constructor(retryAfterSeconds: number) {
    super('rate limited');
    this.name = 'RateLimitedError';
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

/** A tag is too long or there are too many (422 invalid_tags). */
export class InvalidTagsError extends Error {
  constructor() {
    super('invalid tags');
    this.name = 'InvalidTagsError';
  }
}

/** The team does not exist in the company (422 unknown_team): it was deleted meanwhile. */
export class UnknownTeamError extends Error {
  constructor() {
    super('unknown team');
    this.name = 'UnknownTeamError';
  }
}

/** The quoted message is not in the conversation, or a message quotes a note (422 reply_to_not_found, spec 0055). */
export class ReplyToNotFoundError extends Error {
  constructor() {
    super('reply_to_not_found');
    this.name = 'ReplyToNotFoundError';
  }
}

/** Why an edit or a deletion of a message was refused (spec 0055 §7). */
export type MessageChangeReason =
  | 'not_author'
  | 'edit_unsupported'
  | 'edit_expired'
  | 'delete_unsupported'
  | 'delete_expired'
  | 'message_pending'
  | 'change_rejected'
  | 'invalid_range'
  | 'file_not_in_message';

/** An edit or a deletion of a message that did not happen: omni changed nothing. */
export class MessageChangeError extends Error {
  readonly reason: MessageChangeReason;
  constructor(reason: MessageChangeReason) {
    super(reason);
    this.name = 'MessageChangeError';
    this.reason = reason;
  }
}

/** The contact has not written within the channel's window: only a template can go (422 reply_window_closed). */
export class ReplyWindowClosedError extends Error {
  constructor() {
    super('reply window closed');
    this.name = 'ReplyWindowClosedError';
  }
}

/** The template is no longer approved or does not exist (422 template_not_found). */
export class TemplateNotFoundError extends Error {
  constructor() {
    super('template not found');
    this.name = 'TemplateNotFoundError';
  }
}

/** A variable of the template is missing, empty or too long (422 template_variables). */
export class TemplateVariablesError extends Error {
  constructor() {
    super('template variables');
    this.name = 'TemplateVariablesError';
  }
}

/**
 * The channel cannot send now: its credentials stopped working (409 credentials_invalid), the inbox
 * is disconnected (409 not_connected), the provider did not answer (503 provider_unavailable) or the
 * channel does not do it (422 capability_unsupported).
 */
export class ChannelError extends Error {
  readonly reason: 'credentials_invalid' | 'not_connected' | 'provider_unavailable' | 'capability_unsupported';
  constructor(reason: ChannelError['reason']) {
    super(reason);
    this.name = 'ChannelError';
    this.reason = reason;
  }
}

/** The text is not valid for the channel, e.g. longer than it allows (422 invalid_message). */
export class InvalidMessageError extends Error {
  constructor() {
    super('invalid message');
    this.name = 'InvalidMessageError';
  }
}

/** More conversations than one bulk operation takes (422 too_many_conversations, spec 0026). */
export class TooManyConversationsError extends Error {
  constructor() {
    super('too many conversations');
    this.name = 'TooManyConversationsError';
  }
}

/** The bulk key was used with another request (409 idempotency_key_reused). */
export class BulkKeyReusedError extends Error {
  constructor() {
    super('idempotency key reused');
    this.name = 'BulkKeyReusedError';
  }
}

/** The macro changed since it was shown (409 macro_changed): show it again before applying. */
export class MacroChangedError extends Error {
  constructor() {
    super('macro changed');
    this.name = 'MacroChangedError';
  }
}

/** A file is not a ready upload of the person here, or was already sent (409 attachment_not_available). */
export class AttachmentNotAvailableError extends Error {
  constructor() {
    super('attachment not available');
    this.name = 'AttachmentNotAvailableError';
  }
}

/** The file is still downloading or failed (409 attachment_not_ready). */
export class AttachmentNotReadyError extends Error {
  constructor() {
    super('attachment not ready');
    this.name = 'AttachmentNotReadyError';
  }
}

/**
 * The channel cannot send one of the files, too large or of a type it does not take
 * (422 attachment_not_supported_by_channel). `attachmentId` names it when the backend says which.
 */
export class AttachmentNotSupportedError extends Error {
  readonly attachmentId: string | null;
  constructor(attachmentId: string | null) {
    super('attachment not supported by the channel');
    this.name = 'AttachmentNotSupportedError';
    this.attachmentId = attachmentId;
  }
}

/** The file is over the size limit (413 attachment_too_large). */
export class AttachmentTooLargeError extends Error {
  constructor() {
    super('attachment too large');
    this.name = 'AttachmentTooLargeError';
  }
}

/** The file's type is refused, for example a web page or a program (415 attachment_type_not_allowed). */
export class AttachmentTypeNotAllowedError extends Error {
  constructor() {
    super('attachment type not allowed');
    this.name = 'AttachmentTypeNotAllowedError';
  }
}

/** The file storage did not answer (503 storage_unavailable). */
export class StorageUnavailableError extends Error {
  constructor() {
    super('storage unavailable');
    this.name = 'StorageUnavailableError';
  }
}

/**
 * A required attribute of the conversation is empty, so it cannot be resolved yet
 * (422 required_attributes_missing, spec 0053): keys names them, sorted.
 */
export class RequiredAttributesMissingError extends Error {
  readonly keys: string[];

  constructor(keys: string[]) {
    super('required attributes missing');
    this.name = 'RequiredAttributesMissingError';
    this.keys = keys;
  }
}

/** Why an answer to a comment, or hiding it, was refused (spec 0061). */
export type CommentFailure = 'private_reply_used' | 'private_reply_expired' | 'not_a_comment' | 'comment_rejected';

export class CommentError extends Error {
  constructor(readonly reason: CommentFailure) {
    super(reason);
    this.name = 'CommentError';
  }
}

export type OptionsFailure = 'options_with_files' | 'options_not_allowed';

/** A message with options that cannot go as it is (spec 0062). */
export class OptionsError extends Error {
  constructor(readonly reason: OptionsFailure) {
    super(reason);
    this.name = 'OptionsError';
  }
}

/** Spec 0083: why a message could not be scheduled or changed. */
export type ScheduleErrorReason = 'invalid_schedule' | 'too_many_scheduled' | 'schedule_done' | 'conversation_resolved';

export class ScheduleError extends Error {
  readonly reason: ScheduleErrorReason;
  constructor(reason: ScheduleErrorReason) {
    super(reason);
    this.name = 'ScheduleError';
    this.reason = reason;
  }
}
