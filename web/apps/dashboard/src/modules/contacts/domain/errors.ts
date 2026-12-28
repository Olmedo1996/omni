// Errors the contacts use cases can return. The adapter translates the problem `code` into
// these; presentation turns them into messages (spec 0007 §9).

class ContactsError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class NoActiveTenantError extends ContactsError {
  constructor() {
    super('NoActiveTenantError', 'no active tenant');
  }
}
export class ActiveTenantChangedError extends ContactsError {
  constructor() {
    super('ActiveTenantChangedError', 'active tenant changed');
  }
}
export class ForbiddenError extends ContactsError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
/** The contact does not exist, or the person may not see it (the same answer). */
export class NotFoundError extends ContactsError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class VersionConflictError extends ContactsError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
/** Another contact of the company has this email or phone. `contactId` is that contact. */
export class DuplicateContactError extends ContactsError {
  readonly contactId: string | null;

  constructor(contactId: string | null) {
    super('DuplicateContactError', 'duplicate contact');
    this.contactId = contactId;
  }
}
/** A deleted contact keeps this email or phone: an administrator can restore it. */
export class DuplicateDeletedContactError extends ContactsError {
  constructor() {
    super('DuplicateDeletedContactError', 'duplicate deleted contact');
  }
}
export class ContactDeletedError extends ContactsError {
  constructor() {
    super('ContactDeletedError', 'contact deleted');
  }
}
export class ContactErasedError extends ContactsError {
  constructor() {
    super('ContactErasedError', 'contact erased');
  }
}
/** The contact was merged into another one (spec 0037). */
export class ContactMergedError extends ContactsError {
  constructor() {
    super('ContactMergedError', 'contact merged');
  }
}
export class SameContactError extends ContactsError {
  constructor() {
    super('SameContactError', 'same contact');
  }
}
/** Both contacts have an active conversation in the same inbox: one must be resolved first. */
export class MergeOpenConversationError extends ContactsError {
  constructor() {
    super('MergeOpenConversationError', 'open conversation in the same inbox');
  }
}
/** The merge was undone already or is older than 7 days. */
export class MergeNotUndoableError extends ContactsError {
  constructor() {
    super('MergeNotUndoableError', 'merge not undoable');
  }
}
/** The possible duplicate was already dismissed or merged (spec 0065). */
export class DuplicateClosedError extends ContactsError {
  constructor() {
    super('DuplicateClosedError', 'duplicate closed');
  }
}
/** The cursor is not valid any more (the secret rotated): start again from the first page. */
export class InvalidCursorError extends ContactsError {
  constructor() {
    super('InvalidCursorError', 'invalid cursor');
  }
}
export class RateLimitedError extends ContactsError {
  readonly retryAfterSeconds: number;

  constructor(retryAfterSeconds: number) {
    super('RateLimitedError', `rate limited for ${retryAfterSeconds}s`);
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ValidationError extends ContactsError {
  readonly fields: FieldError[];

  constructor(fields: FieldError[]) {
    super('ValidationError', 'validation failed');
    this.fields = fields;
  }
}
