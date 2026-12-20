// Errors the SLA adapter returns. It translates the problem `code` into these; presentation
// turns them into messages (spec 0034 §7).

class SlaError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends SlaError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends SlaError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class NameTakenError extends SlaError {
  constructor() {
    super('NameTakenError', 'name taken');
  }
}
/** Someone else saved a change first: read it again. */
export class VersionConflictError extends SlaError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class PolicyArchivedError extends SlaError {
  constructor() {
    super('PolicyArchivedError', 'policy archived');
  }
}
export class ConversationResolvedError extends SlaError {
  constructor() {
    super('ConversationResolvedError', 'conversation resolved');
  }
}
export class RateLimitedError extends SlaError {
  constructor(readonly retryAfterSeconds: number) {
    super('RateLimitedError', 'rate limited');
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ValidationError extends SlaError {
  constructor(readonly fields: FieldError[]) {
    super('ValidationError', 'validation failed');
  }
}
