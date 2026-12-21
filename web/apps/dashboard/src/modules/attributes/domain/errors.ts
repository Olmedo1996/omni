// Errors of the attributes and views adapter. It translates the problem `code` into these;
// presentation turns them into messages (spec 0038 §7).

class AttributesError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends AttributesError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends AttributesError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
/** Someone else saved a change first: read it again. */
export class VersionConflictError extends AttributesError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class KeyTakenError extends AttributesError {
  constructor() {
    super('KeyTakenError', 'key taken');
  }
}
export class ReservedKeyError extends AttributesError {
  constructor() {
    super('ReservedKeyError', 'reserved key');
  }
}
/** The values of a deleted attribute with that key are still being removed. */
export class KeyBeingCleanedError extends AttributesError {
  constructor() {
    super('KeyBeingCleanedError', 'key being cleaned');
  }
}
export class AttributeLimitError extends AttributesError {
  constructor() {
    super('AttributeLimitError', 'attribute limit');
  }
}
/** The change removes options that `count` contacts or conversations still hold. */
export class OptionInUseError extends AttributesError {
  constructor(readonly count: number) {
    super('OptionInUseError', 'option in use');
  }
}
export class ViewNameTakenError extends AttributesError {
  constructor() {
    super('ViewNameTakenError', 'view name taken');
  }
}
export class ViewLimitError extends AttributesError {
  constructor() {
    super('ViewLimitError', 'view limit');
  }
}
/** A condition of the filter is not valid; `index` is its place, or -1. */
export class InvalidFilterError extends AttributesError {
  constructor(
    readonly index: number,
    readonly reason: string,
  ) {
    super('InvalidFilterError', 'invalid filter');
  }
}
export class RateLimitedError extends AttributesError {
  constructor(readonly retryAfterSeconds: number) {
    super('RateLimitedError', 'rate limited');
  }
}

export interface FieldError {
  field: string;
  code: string;
}

/** 422: the fields that failed. For values, field is the attribute key and code unknown or invalid. */
export class ValidationError extends AttributesError {
  constructor(readonly fields: FieldError[]) {
    super('ValidationError', 'validation failed');
  }
}
