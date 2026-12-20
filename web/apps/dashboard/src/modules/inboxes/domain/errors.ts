// Errors the inboxes use cases can return. The adapter translates the problem `code` into these;
// presentation turns them into messages (spec 0008 §7).

class InboxesError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class NoActiveTenantError extends InboxesError {
  constructor() {
    super('NoActiveTenantError', 'no active tenant');
  }
}
export class ActiveTenantChangedError extends InboxesError {
  constructor() {
    super('ActiveTenantChangedError', 'active tenant changed');
  }
}
export class ForbiddenError extends InboxesError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
/** The inbox does not exist, or the person has no access to it (the same answer). */
export class NotFoundError extends InboxesError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class VersionConflictError extends InboxesError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class InboxNameTakenError extends InboxesError {
  constructor() {
    super('InboxNameTakenError', 'inbox name taken');
  }
}
export class InboxArchivedError extends InboxesError {
  constructor() {
    super('InboxArchivedError', 'inbox archived');
  }
}
export class AlreadyActiveError extends InboxesError {
  constructor() {
    super('AlreadyActiveError', 'already active');
  }
}
/** The company already has this account in the inbox `inboxId` (the only case that names one). */
export class AlreadyConnectedError extends InboxesError {
  readonly inboxId: string | null;

  constructor(inboxId: string | null) {
    super('AlreadyConnectedError', 'account already connected');
    this.inboxId = inboxId;
  }
}
/** Another company has the account. Nothing more is known, on purpose. */
export class ExternalIdInUseError extends InboxesError {
  constructor() {
    super('ExternalIdInUseError', 'account in use');
  }
}
export class UnknownProviderError extends InboxesError {
  constructor() {
    super('UnknownProviderError', 'unknown provider');
  }
}
export class InvalidMemberError extends InboxesError {
  constructor() {
    super('InvalidMemberError', 'invalid member');
  }
}
export class CredentialsRejectedError extends InboxesError {
  constructor() {
    super('CredentialsRejectedError', 'credentials rejected');
  }
}
export class InboxLimitReachedError extends InboxesError {
  constructor() {
    super('InboxLimitReachedError', 'inbox limit reached');
  }
}
/** Reconnecting with another account than the inbox had. */
export class ExternalIdMismatchError extends InboxesError {
  constructor() {
    super('ExternalIdMismatchError', 'external id mismatch');
  }
}
/** The channel could not be reached: nothing was saved, trying again is fine. */
export class ProviderUnavailableError extends InboxesError {
  constructor() {
    super('ProviderUnavailableError', 'provider unavailable');
  }
}

/** The phone number is not in the business account given (spec 0020). */
export class PhoneNotInAccountError extends InboxesError {
  constructor() {
    super('PhoneNotInAccountError', 'phone not in business account');
  }
}
/** The token works but lacks the permissions to read or send (spec 0020). */
export class CredentialsMissingPermissionError extends InboxesError {
  constructor() {
    super('CredentialsMissingPermissionError', 'credentials missing permission');
  }
}
/** Why a mail server refused a mailbox (spec 0035). */
export type MailboxRejection = 'imapLogin' | 'smtpLogin' | 'unreachable' | 'privateNetwork' | 'insecure';
/** A mail server refused the mailbox: which one and why, so the admin knows what to fix. */
export class MailboxRejectedError extends InboxesError {
  constructor(readonly reason: MailboxRejection) {
    super('MailboxRejectedError', `mailbox rejected: ${reason}`);
  }
}
/** The inbox is disconnected: it is reconnected, not given a new token. */
export class NotConnectedError extends InboxesError {
  constructor() {
    super('NotConnectedError', 'not connected');
  }
}
/** The channel does not do this, such as registering its webhook (spec 0021). */
export class CapabilityUnsupportedError extends InboxesError {
  constructor() {
    super('CapabilityUnsupportedError', 'capability unsupported');
  }
}
export class RateLimitedError extends InboxesError {
  readonly retryAfterSeconds: number;

  constructor(retryAfterSeconds: number) {
    super('RateLimitedError', `rate limited for ${retryAfterSeconds}s`);
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

/** "Check now" was asked less than a minute ago (spec 0023). */
export class CheckTooSoonError extends InboxesError {
  readonly retryAfterSeconds: number;

  constructor(retryAfterSeconds: number) {
    super('CheckTooSoonError', `check too soon, retry in ${retryAfterSeconds}s`);
    this.retryAfterSeconds = retryAfterSeconds;
  }
}
/** Someone changed the connection at the same time (two URL changes): reload and try again. */
export class StaleConnectionError extends InboxesError {
  constructor() {
    super('StaleConnectionError', 'stale connection');
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ValidationError extends InboxesError {
  readonly fields: FieldError[];

  constructor(fields: FieldError[]) {
    super('ValidationError', 'validation failed');
    this.fields = fields;
  }
}

/** Only a failed receipt can be replayed (it was replayed already, or it is not failed). */
export class ReceiptNotReplayableError extends InboxesError {
  constructor() {
    super('ReceiptNotReplayableError', 'receipt not replayable');
  }
}
