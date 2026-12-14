// Errors the sign-in calls can return. The adapter translates the problem `code` into these;
// presentation turns them into messages (spec 0022 §5).

class SsoError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends SsoError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends SsoError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
/** Someone changed it meanwhile: reload and try again. */
export class VersionConflictError extends SsoError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}

/** A refusal with its own message: the code says which (provider_in_use, domain_taken…). */
export class SsoRuleError extends SsoError {
  readonly code: string;

  constructor(code: string) {
    super('SsoRuleError', code);
    this.code = code;
  }
}

export class RateLimitedError extends SsoError {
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

export class ValidationError extends SsoError {
  readonly fields: FieldError[];

  constructor(fields: FieldError[]) {
    super('ValidationError', 'validation failed');
    this.fields = fields;
  }
}
