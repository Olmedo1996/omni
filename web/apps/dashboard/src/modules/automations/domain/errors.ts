// Errors the automations adapter returns. It translates the problem `code` into these;
// presentation turns them into messages (spec 0031 §7).

class AutomationsError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends AutomationsError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends AutomationsError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class NameTakenError extends AutomationsError {
  constructor() {
    super('NameTakenError', 'name taken');
  }
}
/** Someone else saved a change first: read it again. */
export class VersionConflictError extends AutomationsError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class LimitReachedError extends AutomationsError {
  constructor() {
    super('LimitReachedError', 'limit reached');
  }
}
export class InvalidOrderError extends AutomationsError {
  constructor() {
    super('InvalidOrderError', 'invalid order');
  }
}

export interface FieldError {
  field: string;
  code: string;
}

/** Fields that are not valid, each with the path the backend names (conditions.groups[0]…). */
export class ValidationError extends AutomationsError {
  constructor(readonly fields: FieldError[]) {
    super('ValidationError', 'validation failed');
  }
}

export class RateLimitedError extends AutomationsError {
  constructor(readonly retryAfterSeconds: number) {
    super('RateLimitedError', 'rate limited');
  }
}
